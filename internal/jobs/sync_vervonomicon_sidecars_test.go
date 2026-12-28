package jobs

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	config2 "go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/tests/test_helper"

	"github.com/stretchr/testify/require"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func TestPlanSidecarSync(t *testing.T) {
	const (
		appName      = testRolesRoot
		hostName     = hostNetwork
		sidecarName  = "sidecar"
		sidecarImage = "image:v1"
		hostImage    = "host:v1"
		envKey       = "SYNC_SIDECAR_TEST_KEY"
		oldValue     = testStaleOld
	)

	value := "sidecar-plan-value"
	desired := verv.Sidecar{
		Name: sidecarName, Image: sidecarImage, Role: verv.SidecarRoleMember,
		Env: map[string]verv.EnvEntry{envKey: {Value: &value}},
	}
	existing := sidecarState{
		name: sidecarName, image: sidecarImage, env: map[string]string{envKey: value},
	}
	host := verv.Sidecar{Name: hostName, Image: hostImage, Role: verv.SidecarRoleHost}
	actualHost := sidecarState{name: hostName, image: hostImage}
	tests := []struct {
		name                        string
		host                        string
		actualHost                  string
		app                         string
		desired                     []verv.Sidecar
		actual                      []sidecarState
		creates, recreates, removes int
		isError                     bool
	}{
		{name: "create", host: appName, actualHost: appName, app: appName, desired: []verv.Sidecar{desired}, creates: 1},
		{
			name: "no op", host: appName, actualHost: appName, app: appName,
			desired: []verv.Sidecar{desired}, actual: []sidecarState{existing},
		},
		{
			name: "recreate image", host: appName, actualHost: appName, app: appName,
			desired: []verv.Sidecar{desired}, actual: []sidecarState{{name: sidecarName, image: oldValue, env: existing.env}},
			recreates: 1,
		},
		{
			name: "recreate env", host: appName, actualHost: appName, app: appName,
			desired:   []verv.Sidecar{desired},
			actual:    []sidecarState{{name: sidecarName, image: sidecarImage, env: map[string]string{envKey: oldValue}}},
			recreates: 1,
		},
		{name: "remove", host: appName, actualHost: appName, app: appName, actual: []sidecarState{existing}, removes: 1},
		{
			name: "host unchanged", host: hostName, actualHost: hostName, app: appName,
			desired: []verv.Sidecar{host}, actual: []sidecarState{actualHost},
		},
		{
			name: "host removed", host: hostName, actualHost: hostName, app: appName,
			actual: []sidecarState{actualHost}, isError: true,
		},
		{
			name: "host image changed", host: hostName, actualHost: hostName, app: appName,
			desired: []verv.Sidecar{host},
			actual:  []sidecarState{{name: hostName, image: oldValue}}, isError: true,
		},
		{
			name: "host marker changed", host: appName, actualHost: hostName, app: appName,
			desired: []verv.Sidecar{host}, actual: []sidecarState{actualHost}, isError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := planSidecarSync(tc.host, tc.actualHost, tc.app, tc.desired, tc.actual, nil)
			if tc.isError {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			require.Len(t, plan.create, tc.creates)
			require.Len(t, plan.recreate, tc.recreates)
			require.Len(t, plan.remove, tc.removes)
		})
	}
}

func TestSyncSidecars_RealDocker(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "sidecar_sync")
	sidecarName := name + "-member"
	config := &container.Config{Image: test_helper.HelloWorldAppImage}
	hostConfig := &container.HostConfig{}
	create := container_runtime.ContainerCreateRequest{
		ContainerName: name,
		Config:        &container_runtime.ContainerConfig{Config: config},
		HostConfig:    &container_runtime.HostConfig{HostConfig: hostConfig},
	}
	root, err := runtime.ContainerCreate(t.Context(), create)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, root.ID) })
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, sidecarName) })

	err = runtime.Start(t.Context(), root.ID)
	require.NoError(t, err)

	cfg := config2.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	store := storage.NewStorageContainer(local_storage.New(nil, nil, cfg))
	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	files, err = vervonomicon.WithNetworkHost(files, "", name)
	require.NoError(t, err)

	value := testJobNameFirst
	entry := verv.Sidecar{
		Name: sidecarName, Image: test_helper.HelloWorldAppImage, Role: verv.SidecarRoleMember,
		Env: map[string]verv.EnvEntry{"SIDE_VALUE": {Value: &value}},
	}

	files, err = vervonomicon.WithSidecars(files, "", []verv.Sidecar{entry})
	require.NoError(t, err)

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	req := &velez_api.UpgradeSmerd_Request{Name: name}
	upgrade := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req}
	payload := &SyncVervonomiconPayload{ServiceName: name, Upgrade: upgrade}
	job := &syncSidecarsJob{storage: store, runtimes: runtimes, payload: payload}

	err = job.Do(t.Context())
	require.NoError(t, err)

	first, found, err := runtime.Inspect(t.Context(), sidecarName)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "container:"+root.ID, string(first.HostConfig.NetworkMode))

	err = job.Do(t.Context())
	require.NoError(t, err)

	unchanged, found, err := runtime.Inspect(t.Context(), sidecarName)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, first.ID, unchanged.ID)

	err = runtime.Stop(t.Context(), sidecarName)
	require.NoError(t, err)

	err = job.Do(t.Context())
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		running, exists, runErr := runtime.IsContainerRunning(t.Context(), sidecarName)

		return runErr == nil && exists && running
	}, 2*time.Second, 50*time.Millisecond)

	value = testJobNameSecond
	files, err = vervonomicon.WithSidecars(files, "", []verv.Sidecar{entry})
	require.NoError(t, err)

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	err = job.Do(t.Context())
	require.NoError(t, err)

	second, found, err := runtime.Inspect(t.Context(), sidecarName)
	require.NoError(t, err)
	require.True(t, found)
	require.NotEqual(t, first.ID, second.ID)
	require.Contains(t, second.Config.Env, "SIDE_VALUE=second")

	files, err = vervonomicon.WithSidecars(files, "", []verv.Sidecar{})
	require.NoError(t, err)

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	err = job.Do(t.Context())
	require.NoError(t, err)

	_, found, err = runtime.Inspect(t.Context(), sidecarName)
	require.NoError(t, err)
	require.False(t, found)
}
