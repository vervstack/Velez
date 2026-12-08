package jobs

import (
	"path/filepath"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/config"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	testSyncDockerNetwork  = "mainnet"
	testSyncStrayNetwork   = "straynet"
	testSyncVcnNetwork     = "closed"
	testSyncApiAlias       = "api"
	testSyncIndexFile      = "vervonomicon.yaml"
	testSyncDeploymentFile = "deployment.yaml"
)

func Test_PlanDockerNetworkSync(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		desired            []verv.Network
		actual             []string
		expectedConnect    []verv.Network
		expectedDisconnect []string
		expectedErr        error
	}{
		{
			name:            "connect missing",
			desired:         []verv.Network{{Type: verv.NetworkTypeDocker, Name: testSyncDockerNetwork}},
			actual:          nil,
			expectedConnect: []verv.Network{{Type: verv.NetworkTypeDocker, Name: testSyncDockerNetwork}},
		},
		{
			name:               "disconnect undeclared",
			desired:            []verv.Network{{Type: verv.NetworkTypeDocker, Name: testSyncDockerNetwork}},
			actual:             []string{testSyncDockerNetwork, testSyncStrayNetwork},
			expectedDisconnect: []string{testSyncStrayNetwork},
		},
		{
			name:               "default networks never disconnected",
			desired:            []verv.Network{},
			actual:             []string{defaultBridgeNetwork, hostNetwork, noneNetwork, testSyncStrayNetwork},
			expectedDisconnect: []string{testSyncStrayNetwork},
		},
		{
			name:               "empty desired disconnects all user defined",
			desired:            []verv.Network{},
			actual:             []string{"b-net", "a-net"},
			expectedDisconnect: []string{"a-net", "b-net"},
		},
		{
			name: "connect sorted by name",
			desired: []verv.Network{
				{Type: verv.NetworkTypeDocker, Name: "b"}, {Type: verv.NetworkTypeDocker, Name: "a"},
			},
			expectedConnect: []verv.Network{
				{Type: verv.NetworkTypeDocker, Name: "a"}, {Type: verv.NetworkTypeDocker, Name: "b"},
			},
		},
		{
			name:        "vcn entry rejected",
			desired:     []verv.Network{{Type: verv.NetworkTypeVcn, Name: testSyncVcnNetwork}},
			expectedErr: errVcnSyncNotImplemented,
		},
		{
			name:    "no changes",
			desired: []verv.Network{{Type: verv.NetworkTypeDocker, Name: testSyncDockerNetwork}},
			actual:  []string{testSyncDockerNetwork},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan, err := planDockerNetworkSync(tt.desired, tt.actual)
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)

				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.expectedConnect, plan.toConnect)
			require.Equal(t, tt.expectedDisconnect, plan.toDisconnect)
		})
	}
}

func newSyncNetworksTestStorage(t *testing.T) *storage.Container {
	t.Helper()

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	return storage.NewStorageContainer(local_storage.New(nil, nil, cfg))
}

func syncNetworksDescriptorFiles(t *testing.T, serviceName string, networks []verv.Network) map[string][]byte {
	t.Helper()

	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + serviceName + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	files, err := vervonomicon.WithNetworks(files, "", networks)
	require.NoError(t, err)

	return files
}

func Test_SyncNetworks_ConnectsAndDisconnects(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "sync_nets")
	createReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig:    &container_runtime.HostConfig{HostConfig: &container.HostConfig{}},
		ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	wantedNet := test_helper.UniqueName(t, "wanted")
	strayNet := test_helper.UniqueName(t, testSyncStrayNetwork)

	err = runtime.CreateNetwork(t.Context(), wantedNet)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.NetworkRemove(t.Context(), wantedNet) })

	err = runtime.CreateNetwork(t.Context(), strayNet)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.NetworkRemove(t.Context(), strayNet) })

	connectReq := container_runtime.ConnectToNetworkRequest{ContainerID: name, NetworkName: strayNet}

	err = runtime.ConnectToNetwork(t.Context(), connectReq)
	require.NoError(t, err)

	store := newSyncNetworksTestStorage(t)
	files := syncNetworksDescriptorFiles(t, name, []verv.Network{
		{Type: verv.NetworkTypeDocker, Name: wantedNet, Aliases: []string{testSyncApiAlias}},
	})

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	upgradeReq := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: upgradeReq},
	}
	job := &syncNetworksJob{storage: store, runtimes: runtimes, payload: payload}

	err = job.Do(t.Context())
	require.NoError(t, err)

	info, found, err := runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)

	endpoint := info.NetworkSettings.Networks[wantedNet]
	require.NotNil(t, endpoint)
	require.Contains(t, endpoint.Aliases, testSyncApiAlias)
	require.NotContains(t, info.NetworkSettings.Networks, strayNet)
}

func Test_SyncNetworks_NilNetworksKeyLeavesAttachmentsUntouched(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "sync_keep")
	createReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig:    &container_runtime.HostConfig{HostConfig: &container.HostConfig{}},
		ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	net := test_helper.UniqueName(t, "keep")

	err = runtime.CreateNetwork(t.Context(), net)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.NetworkRemove(t.Context(), net) })

	connectReq := container_runtime.ConnectToNetworkRequest{ContainerID: name, NetworkName: net}

	err = runtime.ConnectToNetwork(t.Context(), connectReq)
	require.NoError(t, err)

	store := newSyncNetworksTestStorage(t)
	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	upgradeReq := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: upgradeReq},
	}
	job := &syncNetworksJob{storage: store, runtimes: runtimes, payload: payload}

	err = job.Do(t.Context())
	require.NoError(t, err)

	info, found, err := runtime.Inspect(t.Context(), name)
	require.NoError(t, err)
	require.True(t, found)
	require.Contains(t, info.NetworkSettings.Networks, net)
}

func Test_SyncNetworks_NamespaceMemberDelegatesToHost(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	hostName := test_helper.UniqueName(t, "sync_nethost")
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

	memberName := test_helper.UniqueName(t, "sync_netmember")
	memberReq := container_runtime.ContainerCreateRequest{
		Config: &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig: &container_runtime.HostConfig{HostConfig: &container.HostConfig{
			NetworkMode: "container:" + container.NetworkMode(host.ID),
		}},
		ContainerName: memberName,
	}
	member, err := runtime.ContainerCreate(t.Context(), memberReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, member.ID) })

	net := test_helper.UniqueName(t, "delegated")

	err = runtime.CreateNetwork(t.Context(), net)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.NetworkRemove(t.Context(), net) })

	store := newSyncNetworksTestStorage(t)
	files := syncNetworksDescriptorFiles(t, memberName, []verv.Network{{Type: verv.NetworkTypeDocker, Name: net}})

	err = store.Vervonomicons().Put(t.Context(), memberName, files)
	require.NoError(t, err)

	upgradeReq := &velez_api.UpgradeSmerd_Request{Name: memberName, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: memberName, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: upgradeReq},
	}
	job := &syncNetworksJob{storage: store, runtimes: runtimes, payload: payload}

	err = job.Do(t.Context())
	require.NoError(t, err)

	hostInfo, found, err := runtime.Inspect(t.Context(), host.ID)
	require.NoError(t, err)
	require.True(t, found)
	require.Contains(t, hostInfo.NetworkSettings.Networks, net)

	memberInfo, found, err := runtime.Inspect(t.Context(), member.ID)
	require.NoError(t, err)
	require.True(t, found)
	require.Empty(t, memberInfo.NetworkSettings.Networks)
}

func Test_SyncNetworks_VcnEntryFails(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "sync_vcn")
	createReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig:    &container_runtime.HostConfig{HostConfig: &container.HostConfig{}},
		ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	store := newSyncNetworksTestStorage(t)
	files := syncNetworksDescriptorFiles(t, name, []verv.Network{{Type: verv.NetworkTypeVcn, Name: testSyncVcnNetwork}})

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	upgradeReq := &velez_api.UpgradeSmerd_Request{Name: name, Environment: environments.DefaultEnvironmentName}
	payload := &SyncVervonomiconPayload{
		ServiceName: name, Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: upgradeReq},
	}
	job := &syncNetworksJob{storage: store, runtimes: runtimes, payload: payload}

	err = job.Do(t.Context())
	require.ErrorIs(t, err, errVcnSyncNotImplemented)
}

func Test_PrepareVervonomiconNetworkSync(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "prep_nets")
	createReq := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: &container.Config{Image: test_helper.HelloWorldAppImage}},
		HostConfig:    &container_runtime.HostConfig{HostConfig: &container.HostConfig{}},
		ContainerName: name,
	}
	created, err := runtime.ContainerCreate(t.Context(), createReq)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	store := newSyncNetworksTestStorage(t)
	entry := verv.Network{Type: verv.NetworkTypeDocker, Name: testSyncDockerNetwork, Aliases: []string{testSyncApiAlias}}

	payload, err := PrepareVervonomiconNetworkSync(
		t.Context(), store, runtimes, environments.DefaultEnvironmentName, name, entry, true)
	require.NoError(t, err)
	require.Nil(t, payload)

	files := map[string][]byte{
		testSyncIndexFile:      []byte("version: '1'\nservice:\n  name: " + name + "\n"),
		testSyncDeploymentFile: []byte("app:\n  image: " + test_helper.HelloWorldAppImage + "\n"),
	}

	err = store.Vervonomicons().Put(t.Context(), name, files)
	require.NoError(t, err)

	payload, err = PrepareVervonomiconNetworkSync(
		t.Context(), store, runtimes, environments.DefaultEnvironmentName, name, entry, true)
	require.NoError(t, err)
	require.NotNil(t, payload)
	require.Equal(t, name, payload.ServiceName)
	require.Equal(t, name, payload.Upgrade.GetUpgradeRequest().GetName())

	stored, err := store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(stored, environments.DefaultEnvironmentName)
	require.NoError(t, err)
	require.Equal(t, []verv.Network{entry}, descriptor.Deployment.Networks)

	payload, err = PrepareVervonomiconNetworkSync(
		t.Context(), store, runtimes, environments.DefaultEnvironmentName, name, entry, false)
	require.NoError(t, err)
	require.NotNil(t, payload)

	stored, err = store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)

	descriptor, err = vervonomicon.MergeEnvironment(stored, environments.DefaultEnvironmentName)
	require.NoError(t, err)
	require.NotNil(t, descriptor.Deployment.Networks)
	require.Empty(t, descriptor.Deployment.Networks)
}

func Test_VervonomiconNetworksStorageRoundTrip(t *testing.T) {
	t.Parallel()

	store := newSyncNetworksTestStorage(t)
	networks := []verv.Network{
		{Type: verv.NetworkTypeDocker, Name: testSyncDockerNetwork, Aliases: []string{testSyncApiAlias}},
		{Type: verv.NetworkTypeVcn, Name: testSyncVcnNetwork},
	}

	files := syncNetworksDescriptorFiles(t, "svc", networks)

	err := store.Vervonomicons().Put(t.Context(), "svc", files)
	require.NoError(t, err)

	stored, err := store.Vervonomicons().Get(t.Context(), "svc")
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(stored, environments.DefaultEnvironmentName)
	require.NoError(t, err)
	require.Equal(t, networks, descriptor.Deployment.Networks)
}
