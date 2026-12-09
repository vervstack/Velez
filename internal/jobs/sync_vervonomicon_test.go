package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/google/uuid"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_SyncVervonomicon_AdoptsHaproxyNetworkBeforeRecreate(t *testing.T) {
	t.Parallel()

	containerService, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "sync_haproxy")
	networkName := test_helper.UniqueName(t, "haproxy_clients")

	err = runtime.CreateNetwork(t.Context(), networkName)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.NetworkRemove(t.Context(), networkName) })

	createReq := container_runtime.ContainerCreateRequest{
		Config: &container_runtime.ContainerConfig{Config: &container.Config{
			Image: test_helper.HelloWorldAppImage, Labels: map[string]string{labels.HaproxyInstanceLabel: name},
		}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{}}, ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name)
		test_helper.RemoveContainer(t, cli, name+"_new")
		test_helper.RemoveContainer(t, cli, name+"_old")
	})

	err = runtime.Start(t.Context(), created.ID)
	require.NoError(t, err)

	connectReq := container_runtime.ConnectToNetworkRequest{ContainerID: name, NetworkName: networkName}

	err = runtime.ConnectToNetwork(t.Context(), connectReq)
	require.NoError(t, err)

	store := newSyncNetworksTestStorage(t)
	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	nodeClients := dockerOnlyNodeClients{docker: test_helper.NewRealDocker(t)}
	upgrade := NewUpgradeSmerdHandler(nodeClients, containerService, nil, runtimes, nil)
	registry := NewRegistry()
	registry.Register(NewSyncVervonomiconHandler(store, runtimes, upgrade))

	engine := NewEngine(store.Tasks(), store.Jobs())
	worker := NewTaskWorker(store.Tasks(), store.Jobs(), registry, "sync-haproxy-test", time.Second, 1)

	t.Cleanup(func() { require.NoError(t, worker.Stop()) })

	req := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req}, IsForced: true,
	}
	task, err := engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.NoError(t, err)

	files, err = store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(files, environments.DefaultEnvironmentName)
	require.NoError(t, err)
	require.Contains(t, descriptor.Deployment.Networks, verv.Network{Type: verv.NetworkTypeDocker, Name: networkName})

	info, found, err := runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)
	require.NotEqual(t, created.ID, info.ID)
	require.Contains(t, info.NetworkSettings.Networks, networkName)

	err = runtime.DisconnectFromNetworks(t.Context(), name, []string{networkName})
	require.NoError(t, err)

	req = &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload = &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req},
	}
	task, err = engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.NoError(t, err)

	info, found, err = runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)
	require.Contains(t, info.NetworkSettings.Networks, networkName)

	entry := verv.Network{Type: verv.NetworkTypeDocker, Name: networkName}

	payload, err = PrepareVervonomiconNetworkSync(
		t.Context(), store, runtimes, environments.DefaultEnvironmentName, name, entry, false,
	)
	require.NoError(t, err)
	require.NotNil(t, payload)

	task, err = engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.NoError(t, err)

	info, found, err = runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)
	require.NotContains(t, info.NetworkSettings.Networks, networkName)
}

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
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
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

	files, err = store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)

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

func Test_SyncUpgrade_PlansNetworkHostMembers(t *testing.T) {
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

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	store := storage.NewStorageContainer(local_storage.New(nil, nil, cfg))
	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + hostName + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: another-image\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), hostName, files)
	require.NoError(t, err)

	hostUpgrade := &velez_api.UpgradeSmerd_Request{Name: hostName, Environment: environments.DefaultEnvironmentName}
	hostPayload := &SyncVervonomiconPayload{
		ServiceName: hostName, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: hostUpgrade},
	}
	diff := &diffVervonomiconJob{storage: store, runtimes: runtimes, payload: hostPayload}

	err = diff.Do(t.Context())
	require.NoError(t, err)
	require.False(t, hostPayload.Upgrade.GetIsSidecarsSkipped())
}

func Test_SyncVervonomicon_EnvDiffRecreates(t *testing.T) {
	t.Parallel()

	containerService, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := "syncenv_" + uuid.NewString()[:8]
	createReq := container_runtime.ContainerCreateRequest{
		Config: &container_runtime.ContainerConfig{Config: &container.Config{
			Image: test_helper.HelloWorldAppImage, Env: []string{"SLICE4_ENV=old"},
		}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{}}, ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name)
		test_helper.RemoveContainer(t, cli, name+"_new")
		test_helper.RemoveContainer(t, cli, name+"_old")
	})

	err = runtime.Start(t.Context(), created.ID)
	require.NoError(t, err)

	store := newSyncNetworksTestStorage(t)
	files := map[string][]byte{
		testSyncIndexFile: []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage +
			"\nenv:\n  SLICE4_ENV:\n    value: new\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	nodeClients := dockerOnlyNodeClients{docker: test_helper.NewRealDocker(t)}
	upgrade := NewUpgradeSmerdHandler(nodeClients, containerService, nil, runtimes, nil)
	registry := NewRegistry()
	registry.Register(NewSyncVervonomiconHandler(store, runtimes, upgrade))

	engine := NewEngine(store.Tasks(), store.Jobs())
	worker := NewTaskWorker(store.Tasks(), store.Jobs(), registry, "sync-env-test", time.Second, 1)

	t.Cleanup(func() { require.NoError(t, worker.Stop()) })

	req := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req},
	}
	task, err := engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.NoError(t, err)

	info, found, err := runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)
	require.NotEqual(t, created.ID, info.ID)
	require.Contains(t, info.Config.Env, "SLICE4_ENV=new")

	desiredEnv := map[string]verv.EnvEntry{"SLICE4_ENV": {Value: ptrString("new")}}
	_, isChanged, err := planEnvSync(desiredEnv, info.Config.Env, nil)
	require.NoError(t, err)
	require.False(t, isChanged)

	files[testSyncDeploymentFile] = []byte("app:\n  image: " + test_helper.HelloWorldAppImage +
		"\nenv:\n  TOKEN:\n    verv_variable: missing\n")
	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	req = &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload = &SyncVervonomiconPayload{ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req}}
	task, err = engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.ErrorIs(t, err, errVervVariableMissing)

	latest, err := engine.Latest(t.Context(), name, SyncVervonomiconAction)
	require.NoError(t, err)
	require.Equal(t, tasks_queries.VelezTaskStatusFAILED, latest.V.Status)

	stored, err := store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, files, stored)
}

func ptrString(value string) *string { return &value }

func Test_PrepareVervonomiconSync_StoresPublishedPorts(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := "syncports_" + uuid.NewString()[:8]
	createReq := container_runtime.ContainerCreateRequest{
		Config:     &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{}}, ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	store := newSyncNetworksTestStorage(t)
	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	hostPort := uint32(18080)
	port := &velez_api.Port{ServicePortNumber: 80, Protocol: velez_api.Port_tcp, ExposedTo: &hostPort}
	req := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	upgrade := &velez_api.UpgradeSmerdTaskPayload{
		UpgradeRequest: req, PortsOverride: &velez_api.UpgradeSmerdTaskPayload_PortsOverride{Ports: []*velez_api.Port{port}},
	}
	payload, err := PrepareVervonomiconSync(t.Context(), store, runtimes, upgrade, true, false)
	require.NoError(t, err)
	require.NotNil(t, payload)

	files, err = store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(files, environments.DefaultEnvironmentName)
	require.NoError(t, err)
	require.NotNil(t, descriptor.Deployment.Published)

	want := []verv.PublishedPort{{Host: 18080, Container: 80, Proto: verv.ProtocolTcp}}
	require.Equal(t, want, *descriptor.Deployment.Published)
}

func Test_SyncVervonomicon_PortDiffRecreates(t *testing.T) {
	t.Parallel()

	listenConfig := net.ListenConfig{}
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)

	hostPort := address.Port

	require.NoError(t, listener.Close())

	containerService, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := "syncports_" + uuid.NewString()[:8]
	createReq := container_runtime.ContainerCreateRequest{
		Config:     &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{}}, ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name)
		test_helper.RemoveContainer(t, cli, name+"_new")
		test_helper.RemoveContainer(t, cli, name+"_old")
	})

	err = runtime.Start(t.Context(), created.ID)
	require.NoError(t, err)

	store := newSyncNetworksTestStorage(t)
	deployment := fmt.Sprintf("app:\n  image: %s\npublished:\n  - host: %d\n    container: 18080\n    proto: tcp\n",
		test_helper.HelloWorldAppImage, hostPort)
	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte(deployment),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	portManager := ports.NewPortManager([]int{hostPort}, nil)
	nodeClients := dockerOnlyNodeClients{docker: test_helper.NewRealDocker(t), portManager: portManager}
	upgrade := NewUpgradeSmerdHandler(nodeClients, containerService, nil, runtimes, nil)
	registry := NewRegistry()
	registry.Register(NewSyncVervonomiconHandler(store, runtimes, upgrade))

	engine := NewEngine(store.Tasks(), store.Jobs())
	worker := NewTaskWorker(store.Tasks(), store.Jobs(), registry, "sync-ports-test", time.Second, 1)

	t.Cleanup(func() { require.NoError(t, worker.Stop()) })

	req := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req},
	}
	task, err := engine.Enqueue(t.Context(), name, SyncVervonomiconAction, payload)
	require.NoError(t, err)

	err = worker.run(t.Context(), task)
	require.NoError(t, err)

	info, found, err := runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)
	require.NotEqual(t, created.ID, info.ID)

	published, err := vervonomicon.PublishedPortsFromInspect(info)
	require.NoError(t, err)

	want := []verv.PublishedPort{{Host: hostPort, Container: 18080, Proto: verv.ProtocolTcp}}
	require.Equal(t, want, published)
}
