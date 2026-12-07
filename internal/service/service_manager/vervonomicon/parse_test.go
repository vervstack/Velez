package vervonomicon

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func TestParse_NoDescriptor(t *testing.T) {
	files := map[string][]byte{
		"deployment.yaml": []byte("app:\n  command: hi\n"),
	}

	_, err := Parse(files)
	require.Error(t, err)
	require.True(t, errors.Is(err, user_errors.ErrVervonomiconDescriptorNotFound))
}

func TestParse_MinimalDescriptor(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`
version: "1"
service:
  name: zpotify
  description: Self-hosted spotify alternative
box: small
`),
	}

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Equal(t, "zpotify", descriptor.Index.Service.Name)
	require.Equal(t, "small", descriptor.Index.Box)
	require.Equal(t, verv.Deployment{}, descriptor.Deployment)
	require.Nil(t, descriptor.Resources)
	require.Equal(t, files, descriptor.Raw)
}

func TestParse_UnrecognisedVersion(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`
version: "2"
service:
  name: zpotify
`),
	}

	descriptor, err := Parse(files)
	require.Error(t, err)
	require.Contains(t, err.Error(), "2")
	require.Equal(t, verv.Descriptor{}, descriptor)
}

func TestParse_PathOverrideResolvesCustomFile(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`
version: "1"
service:
  name: zpotify
deployment: custom_deploy.yaml
`),
		"custom_deploy.yaml": []byte(`
app:
  command: run.sh
`),
		// deployment.yaml, the conventional default, is deliberately absent
		// to prove the override actually took effect.
	}

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Equal(t, "run.sh", descriptor.Deployment.App.Command)
}

func TestParse_MissingOptionalFileIsNotAnError(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`
version: "1"
service:
  name: zpotify
`),
	}

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Equal(t, verv.Ingress{}, descriptor.Ingress)
	require.Equal(t, verv.Auth{}, descriptor.Auth)
}

func TestParse_MalformedReferencedFileIsAnError(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`
version: "1"
service:
  name: zpotify
`),
		"resources.yaml": []byte("this is not: [a valid, resources list"),
	}

	_, err := Parse(files)
	require.Error(t, err)
}

func TestParse_ResourcesIsAFlatList(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`
version: "1"
service:
  name: zpotify
`),
		"resources.yaml": []byte(`
- name: pg
  type: postgres
  isolation: shared_pool
  box: medium
  binds_to: data_sources.postgres
- name: storage
  type: local_volume
  container_path: /data
  sticky: true
`),
	}

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Len(t, descriptor.Resources, 2)
	require.Equal(t, "pg", descriptor.Resources[0].Name)
	require.Equal(t, verv.IsolationSharedPool, descriptor.Resources[0].Isolation)
	require.Equal(t, "storage", descriptor.Resources[1].Name)
	require.True(t, descriptor.Resources[1].Sticky)
}

func TestParseProbeMapping(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte("version: \"1\"\nservice:\n  name: app\n"),
		defaultDeploymentFile: []byte(`app:
  readiness_probe:
    type: http
    http_target: {path: /, expected_status: 200}
    interval_second: 5
    timeout_second: 3
    retries: 12
`),
	}
	descriptor, err := Parse(files)
	require.NoError(t, err)

	resolver := NewBoxResolver(newFakeBoxLookup())
	request, err := resolver.ResolveRequest(context.Background(), descriptor, "dev", "")
	require.NoError(t, err)
	require.Equal(t, "/", request.GetReadinessProbe().GetHttpTarget().GetPath())
	require.EqualValues(t, 200, request.GetReadinessProbe().GetHttpTarget().GetExpectedStatus())
}

const (
	cronTestCommand     = "cleanup-now"
	cronTestOutput      = "/cleanup-finished"
	cronTestHookCommand = "touch"
)

func TestMergeEnvironment_Crons(t *testing.T) {
	files := map[string][]byte{
		indexFileName: []byte(`version: "1"
service: {name: demo}
crons:
  - name: cleanup
    schedule: "0 3 * * *"
    image: alpine
    command: ["cleanup-now"]
    env: {MODE: cleanup}
    volumes: [{name: data, path: /data}]
    on_success:
      - exec: {container_name: app, command: ["touch", "/cleanup-finished"]}
`),
		"prod/vervonomicon.yaml": []byte(`crons:
  - name: cleanup
    schedule: "0 4 * * *"
`),
	}

	descriptor, err := MergeEnvironment(files, "prod")
	require.NoError(t, err)
	require.Len(t, descriptor.Index.Crons, 1)

	cron := descriptor.Index.Crons[0]
	require.Equal(t, "0 4 * * *", cron.Schedule)
	require.Equal(t, "alpine", cron.Image)
	require.Equal(t, []string{cronTestCommand}, cron.Command)
	require.Equal(t, "cleanup", cron.Env["MODE"])
	require.Equal(t, "/data", cron.Volumes[0].Path)
	require.Equal(t, "app", cron.OnSuccess[0].Exec.ContainerName)
	require.Equal(t, []string{cronTestHookCommand, cronTestOutput}, cron.OnSuccess[0].Exec.Command)

	resolved, err := MarshalResolvedYaml(descriptor)
	require.NoError(t, err)
	require.Contains(t, string(resolved), "crons:")
	require.Contains(t, string(resolved), "0 4 * * *")
}

func TestResolveCrons(t *testing.T) {
	descriptor := verv.Descriptor{Index: verv.Index{Crons: []verv.Cron{{
		Name: "cleanup", Schedule: "0 3 * * *", Image: "alpine", Command: []string{cronTestCommand},
		Env:     map[string]string{"MODE": "cleanup"},
		Volumes: []verv.VolumeMount{{Name: "data", Path: "/data", Subpath: "tmp", IsReadOnly: true}},
		OnSuccess: []verv.CronHook{{Exec: verv.CronExec{
			ContainerName: "app", Command: []string{cronTestHookCommand, cronTestOutput},
		}}},
	}}}}

	jobs := ResolveCrons(descriptor, "service", "prod")
	require.Len(t, jobs, 1)
	require.Equal(t, "service", jobs[0].GetServiceName())
	require.Equal(t, "prod", jobs[0].GetEnvironment())
	require.Equal(t, "cleanup", jobs[0].GetName())
	require.Equal(t, "0 3 * * *", jobs[0].GetSchedule())
	require.Equal(t, "alpine", jobs[0].GetImage())
	require.Equal(t, []string{cronTestCommand}, jobs[0].GetCommand())
	require.Equal(t, "cleanup", jobs[0].GetEnv()["MODE"])
	require.Equal(t, "data", jobs[0].GetVolumes()[0].GetVolumeName())
	require.Equal(t, "/data", jobs[0].GetVolumes()[0].GetContainerPath())
	require.Equal(t, "tmp", jobs[0].GetVolumes()[0].GetSubpath())
	require.True(t, jobs[0].GetVolumes()[0].GetIsReadOnly())
	require.Equal(t, "app", jobs[0].GetOnSuccess()[0].GetExec().GetContainerName())
	require.Equal(t, []string{cronTestHookCommand, cronTestOutput}, jobs[0].GetOnSuccess()[0].GetExec().GetCommand())
}
