package jobs

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_ImageSyncNeeded(t *testing.T) {
	t.Parallel()
	require.False(t, imageSyncNeeded("image:v1", "image:v1", false))
	require.True(t, imageSyncNeeded("image:v2", "image:v1", false))
	require.True(t, imageSyncNeeded("image:v1", "image:v1", true))
}

func Test_SyncVervonomicon_MissingDescriptor(t *testing.T) {
	t.Parallel()

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	store := storage.NewStorageContainer(local_storage.New(nil, nil, cfg))
	payload := &SyncVervonomiconPayload{ServiceName: "missing"}
	job := &diffVervonomiconJob{storage: store, payload: payload}
	err := job.Do(t.Context())
	require.ErrorIs(t, err, errVervonomiconMissing)
}

func Test_SyncVervonomiconPayload_OneofJsonRoundTrip(t *testing.T) {
	t.Parallel()

	target := &velez_api.Probe_HttpTarget{Path: "/health"}
	probe := &velez_api.Probe{Target: &velez_api.Probe_HttpTarget_{HttpTarget: target}}
	req := &velez_api.CreateSmerd_Request{LivenessProbe: probe}
	payload := &SyncVervonomiconPayload{ServiceName: "app", Upgrade: &velez_api.UpgradeSmerdTaskPayload{Request: req}}
	data, err := json.Marshal(payload)
	require.NoError(t, err)

	var restored SyncVervonomiconPayload

	err = json.Unmarshal(data, &restored)
	require.NoError(t, err)
	require.Equal(t, "/health", restored.Upgrade.GetRequest().GetLivenessProbe().GetHttpTarget().GetPath())
}

type syncTestJob struct {
	calls int
	err   error
}

func (j *syncTestJob) Do(_ context.Context) error {
	j.calls++

	return j.err
}

func Test_SyncUpgradeJob_NoOpAndFailure(t *testing.T) {
	t.Parallel()

	inner := &syncTestJob{err: errVervonomiconImageMissing}
	payload := &SyncVervonomiconPayload{IsNoop: true}
	job := &syncUpgradeJob{payload: payload, inner: inner}
	err := job.Do(t.Context())
	require.NoError(t, err)
	require.Zero(t, inner.calls)

	payload.IsNoop = false
	err = job.Do(t.Context())
	require.ErrorIs(t, err, errVervonomiconImageMissing)
	require.Equal(t, 1, inner.calls)
}

func Test_SyncVervonomicon_RealContainer(t *testing.T) {
	t.Parallel()

	containerService, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "sync_image")
	createReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig:    &container_runtime.HostConfig{HostConfig: &container.HostConfig{}},
		ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	store := storage.NewStorageContainer(local_storage.New(nil, nil, cfg))
	files := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		"deployment.yaml":   []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	nodeClients := dockerOnlyNodeClients{docker: test_helper.NewRealDocker(t)}
	upgrade := NewUpgradeSmerdHandler(nodeClients, containerService, nil, runtimes, nil)
	registry := NewRegistry()
	registry.Register(NewSyncVervonomiconHandler(store, runtimes, upgrade))

	engine := NewEngine(store.Tasks(), store.Jobs())
	worker := NewTaskWorker(store.Tasks(), store.Jobs(), registry, "sync-test", time.Second, 1)

	t.Cleanup(func() { require.NoError(t, worker.Stop()) })

	req := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	upgradePayload := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req}
	payload := &SyncVervonomiconPayload{ServiceName: name, Upgrade: upgradePayload}
	task, err := engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.NoError(t, err)

	latest, err := engine.Latest(t.Context(), name, SyncVervonomiconAction)
	require.NoError(t, err)
	require.Equal(t, tasks_queries.VelezTaskStatusDONE, latest.V.Status)

	files, err = vervonomicon.WithImage(files, environments.DefaultEnvironmentName, "bad image name")
	require.NoError(t, err)

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	task, err = engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.Error(t, err)

	latest, err = engine.Latest(t.Context(), name, SyncVervonomiconAction)
	require.NoError(t, err)
	require.Equal(t, tasks_queries.VelezTaskStatusFAILED, latest.V.Status)

	stored, err := store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, files, stored)

	var after SyncVervonomiconPayload

	err = json.Unmarshal(latest.V.Context.RawMessage, &after)
	require.NoError(t, err)
	require.Equal(t, "bad image name", after.Upgrade.GetUpgradeRequest().GetImage())
}

func Test_SyncUpgrade_PreservesSharedNetworkNamespace(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	hostName := test_helper.UniqueName(t, "sync_host")
	hostReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig:    &container_runtime.HostConfig{HostConfig: &container.HostConfig{}},
		ContainerName: hostName,
	}
	host, err := runtime.ContainerCreate(t.Context(), hostReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, host.ID) })

	err = runtime.Start(t.Context(), host.ID)
	require.NoError(t, err)

	appName := test_helper.UniqueName(t, "sync_member")
	oldReq := container_runtime.ContainerCreateRequest{
		Config: &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{
			NetworkMode: "container:" + container.NetworkMode(host.ID),
		}},
		ContainerName: appName,
	}
	old, err := runtime.ContainerCreate(t.Context(), oldReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, old.ID) })

	newName := appName + "_replacement"
	createReq := &velez_api.CreateSmerd_Request{
		Name: newName, ImageName: test_helper.HelloWorldAppImage,
		Environment: environments.DefaultEnvironmentName, Settings: &velez_api.Container_Settings{},
	}
	payload := &velez_api.UpgradeSmerdTaskPayload{Request: createReq, OldContainerId: &old.ID}
	nodeClients := dockerOnlyNodeClients{docker: test_helper.NewRealDocker(t)}
	job := &createContainerJob{
		nodeClients: nodeClients, runtimes: runtimes, req: payload, ctx: payload, preserveMemberNetwork: true,
	}

	err = job.Do(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, payload.GetContainerId()) })

	replacement, found, err := runtime.Inspect(t.Context(), payload.GetContainerId())
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "container:"+host.ID, string(replacement.HostConfig.NetworkMode))

	_, found, err = runtime.Inspect(t.Context(), host.ID)
	require.NoError(t, err)
	require.True(t, found)

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	store := storage.NewStorageContainer(local_storage.New(nil, nil, cfg))
	files := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: " + hostName + "\n"),
		"deployment.yaml":   []byte("app:\n  image: another-image\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), hostName, files)
	require.NoError(t, err)

	hostUpgrade := &velez_api.UpgradeSmerd_Request{Name: hostName, Environment: environments.DefaultEnvironmentName}
	hostPayload := &SyncVervonomiconPayload{
		ServiceName: hostName, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: hostUpgrade},
	}
	diff := &diffVervonomiconJob{storage: store, runtimes: runtimes, payload: hostPayload}

	err = diff.Do(t.Context())
	require.ErrorIs(t, err, errSyncNetworkHost)
}
