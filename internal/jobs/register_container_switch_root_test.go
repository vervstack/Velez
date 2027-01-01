package jobs

import (
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	testSwitchOldRootId = "oldrootid0123456789"
	testSwitchNewRootId = "newrootid0123456789"
	testSwitchNetwork   = "app_net"
	testSwitchPort      = nat.Port("80/tcp")
	testSwitchHostIp    = "0.0.0.0"
	testSwitchAlias     = "web"
)

func newSwitchPayload(rootName, rootId string) *velez_api.RegisterContainerTaskPayload {
	return &velez_api.RegisterContainerTaskPayload{
		ContainerId:               "serviceid",
		ContainerName:             testRolesService,
		RootContainerId:           rootId,
		RootContainerName:         rootName,
		PreviousRootContainerId:   testSwitchOldRootId,
		PreviousRootContainerName: testRolesRoot,
		SidecarContainerNames:     []string{testRolesRoot, testRolesOther},
	}
}

func Test_SwitchSidecarNames(t *testing.T) {
	t.Parallel()

	plan := networkGroupPlan{SidecarNames: []string{testRolesService, testRolesOther}}

	cases := []struct {
		name        string
		names       switchRoleNames
		isStatefull bool
		want        []string
	}{
		{
			name:  "single node, new root is the service",
			names: switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesService},
			want:  []string{testRolesRoot, testRolesOther},
		},
		{
			name:        "cluster, new root is the service",
			names:       switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesService},
			isStatefull: true,
			want:        []string{testRolesRoot, testRolesOther},
		},
		{
			name:  "single node, service is another member",
			names: switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesOther},
			want:  []string{testRolesRoot, testRolesOther},
		},
		{
			name:        "cluster, service is another member",
			names:       switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesOther},
			isStatefull: true,
			want:        []string{testRolesRoot, testRolesService},
		},
		{
			name:  "single node, old root is the service",
			names: switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesRoot},
			want:  []string{testRolesRoot, testRolesOther},
		},
		{
			name:        "cluster, old root is the service",
			names:       switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesRoot},
			isStatefull: true,
			want:        []string{testRolesOther, testRolesService},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := switchSidecarNames(plan, tc.names, tc.isStatefull)
			require.NoError(t, err)
			require.ElementsMatch(t, tc.want, got)
		})
	}
}

func Test_SwitchSidecarNames_RejectsUnadoptableRoles(t *testing.T) {
	t.Parallel()

	names := switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesService}

	t.Run("registered root", func(t *testing.T) {
		t.Parallel()

		plan := networkGroupPlan{IsRootRegistered: true, SidecarNames: []string{testRolesService}}

		_, err := switchSidecarNames(plan, names, false)
		require.ErrorIs(t, err, user_errors.ErrContainerAlreadyLinked)
	})

	t.Run("registered new root", func(t *testing.T) {
		t.Parallel()

		plan := networkGroupPlan{SidecarNames: []string{testRolesOther}}

		_, err := switchSidecarNames(plan, names, false)
		require.ErrorIs(t, err, user_errors.ErrContainerAlreadyLinked)
	})

	t.Run("registered service", func(t *testing.T) {
		t.Parallel()

		plan := networkGroupPlan{SidecarNames: []string{testRolesService}}
		other := switchRoleNames{OldRoot: testRolesRoot, NewRoot: testRolesService, Service: testRolesOther}

		_, err := switchSidecarNames(plan, other, false)
		require.ErrorIs(t, err, user_errors.ErrContainerAlreadyLinked)
	})
}

func Test_NewSwitchRootPlan_NewRootIsService(t *testing.T) {
	t.Parallel()

	payload := newSwitchPayload("", "")

	payload.SidecarContainerNames = []string{testRolesRoot, testRolesOther}

	plan := newSwitchRootPlan(payload)

	require.True(t, plan.IsNewRootService)
	require.Equal(t, "serviceid", plan.NewRootId)
	require.Equal(t, testRolesService, plan.NewRootName)
	require.Equal(t, testSwitchOldRootId, plan.OldRootId)
	require.Equal(t, []string{testRolesRoot, testRolesOther}, plan.Members)
}

func Test_NewSwitchRootPlan_NewRootIsNotService(t *testing.T) {
	t.Parallel()

	payload := newSwitchPayload(testRolesOther, testSwitchNewRootId)

	payload.SidecarContainerNames = []string{testRolesRoot}

	plan := newSwitchRootPlan(payload)

	require.False(t, plan.IsNewRootService)
	require.Equal(t, testSwitchNewRootId, plan.NewRootId)
	require.Equal(t, testRolesOther, plan.NewRootName)
	require.Equal(t, []string{testRolesRoot, testRolesService}, plan.Members)
}

func Test_NewSwitchRootPlan_OldRootAsServiceIsListedOnce(t *testing.T) {
	t.Parallel()

	payload := newSwitchPayload(testRolesOther, testSwitchNewRootId)

	payload.ContainerName = testRolesRoot

	plan := newSwitchRootPlan(payload)

	require.Equal(t, []string{testRolesRoot}, plan.Members)
}

func newSwitchOldRoot() container.InspectResponse {
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:   testSwitchOldRootId,
			Name: "/" + testRolesRoot,
			HostConfig: &container.HostConfig{
				NetworkMode:  testSwitchNetwork,
				PortBindings: nat.PortMap{testSwitchPort: {{HostPort: ""}}},
			},
		},
		Config:          &container.Config{Image: "nginx:1", ExposedPorts: nat.PortSet{testSwitchPort: {}}},
		NetworkSettings: newSwitchNetworkSettings(),
	}
}

func newSwitchNetworkSettings() *container.NetworkSettings {
	settings := &container.NetworkSettings{
		Networks: map[string]*network.EndpointSettings{
			testSwitchNetwork: {
				NetworkID: "net1",
				Aliases:   []string{testSwitchAlias, testSwitchOldRootId[:12], testSwitchAlias},
			},
			"extra_net": {NetworkID: "net2", Aliases: []string{"extra"}},
		},
	}

	settings.Ports = nat.PortMap{testSwitchPort: {{HostIP: testSwitchHostIp, HostPort: "32768"}}}

	return settings
}

func newSwitchNewRoot() container.InspectResponse {
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:   testSwitchNewRootId,
			Name: "/" + testRolesService,
			HostConfig: &container.HostConfig{
				NetworkMode: container.NetworkMode(networkModeOfPrefix + testSwitchOldRootId),
				DNS:         []string{"1.1.1.1"},
			},
		},
		Config: &container.Config{
			Image:    "tailscale:1",
			Hostname: "host",
			Labels:   map[string]string{testKeepLabel: "me", labels.DisplayNameLabel: testStaleOld},
		},
	}
}

func Test_MovedPortBindings_UsesPublishedHostPorts(t *testing.T) {
	t.Parallel()

	bindings := movedPortBindings(newSwitchOldRoot())

	require.Equal(t, nat.PortMap{testSwitchPort: {{HostIP: testSwitchHostIp, HostPort: "32768"}}}, bindings)
}

func Test_MovedPortBindings_FallsBackToConfiguredBindings(t *testing.T) {
	t.Parallel()

	oldRoot := newSwitchOldRoot()

	oldRoot.NetworkSettings = nil

	require.Equal(t, oldRoot.HostConfig.PortBindings, movedPortBindings(oldRoot))
}

func Test_MovedAliases_DropsShortIdAndKeepsOldName(t *testing.T) {
	t.Parallel()

	oldRoot := newSwitchOldRoot()

	aliases := movedAliases(oldRoot, oldRoot.NetworkSettings.Networks[testSwitchNetwork])

	require.Equal(t, []string{testSwitchAlias, testRolesRoot}, aliases)
}

func Test_MovedNetworkingConfig(t *testing.T) {
	t.Parallel()

	t.Run("user defined network carries aliases", func(t *testing.T) {
		t.Parallel()

		config := movedNetworkingConfig(newSwitchOldRoot())
		require.NotNil(t, config)
		require.Equal(t, []string{testSwitchAlias, testRolesRoot}, config.EndpointsConfig[testSwitchNetwork].Aliases)
		require.NotContains(t, config.EndpointsConfig, "extra_net")
	})

	t.Run("default bridge gets no aliases", func(t *testing.T) {
		t.Parallel()

		oldRoot := newSwitchOldRoot()

		oldRoot.HostConfig.NetworkMode = defaultNetworkMode
		oldRoot.NetworkSettings.Networks[defaultBridgeNetwork] = &network.EndpointSettings{NetworkID: "bridge1"}

		config := movedNetworkingConfig(oldRoot)
		require.NotNil(t, config)
		require.Empty(t, config.EndpointsConfig[defaultBridgeNetwork].Aliases)
	})

	t.Run("host network has no endpoint", func(t *testing.T) {
		t.Parallel()

		oldRoot := newSwitchOldRoot()

		oldRoot.HostConfig.NetworkMode = hostNetwork

		require.Nil(t, movedNetworkingConfig(oldRoot))
	})
}

func Test_NewRootCreateRequest_TakesOverOldRootNetwork(t *testing.T) {
	t.Parallel()

	oldRoot := newSwitchOldRoot()
	plan := switchRootPlan{OldRootId: testSwitchOldRootId, NewRootName: testRolesService, IsNewRootService: true}
	stamped := switchedRootLabels(testSwitchAlias, plan, testSwitchOldRootId)

	req := newRootCreateRequest(testRolesService, stamped, oldRoot, newSwitchNewRoot())

	require.Equal(t, testRolesService, req.ContainerName)
	require.Equal(t, container.NetworkMode(testSwitchNetwork), req.HostConfig.NetworkMode)
	require.Equal(t, oldRoot.NetworkSettings.Ports, req.HostConfig.PortBindings)
	require.Equal(t, oldRoot.Config.ExposedPorts, req.Config.ExposedPorts)
	require.Empty(t, req.HostConfig.DNS, "the new root's own DNS is replaced by the old root's")
	require.Equal(t, "tailscale:1", req.Config.Image)
	require.Equal(t, testSwitchAlias, req.Config.Labels[labels.VervServiceLabel])
	require.Equal(t, testSwitchAlias, req.Config.Labels[labels.DisplayNameLabel])
	require.Equal(t, testSwitchOldRootId, req.Config.Labels[labels.OnboardedFromLabel])
	require.Equal(t, "me", req.Config.Labels[testKeepLabel])
	require.NotNil(t, req.NetworkingConfig)
}

func Test_SwitchedRootLabels(t *testing.T) {
	t.Parallel()

	t.Run("service root has display name and no sidecar marker", func(t *testing.T) {
		t.Parallel()

		stamped := switchedRootLabels(testSwitchAlias, switchRootPlan{IsNewRootService: true}, testSwitchOldRootId)

		require.Contains(t, stamped, labels.DisplayNameLabel)
		require.NotContains(t, stamped, labels.Sidecar)
		require.Equal(t, testSwitchOldRootId, stamped[labels.OnboardedFromLabel])
	})

	t.Run("resource root is a sidecar without display name", func(t *testing.T) {
		t.Parallel()

		stamped := switchedRootLabels(testSwitchAlias, switchRootPlan{}, testSwitchOldRootId)

		require.NotContains(t, stamped, labels.DisplayNameLabel)
		require.Contains(t, stamped, labels.Sidecar)
		require.Equal(t, testSwitchOldRootId, stamped[labels.OnboardedFromLabel])
	})
}

type switchPullSetup struct {
	runtimes   container_runtime.RuntimeResolver
	cli        client.APIClient
	payload    *velez_api.RegisterContainerTaskPayload
	memberName string
	oldRoot    container.InspectResponse
	newRoot    container.InspectResponse
	member     container.InspectResponse
}

func newSwitchPullSetup(t *testing.T) switchPullSetup {
	t.Helper()

	return newSwitchPullSetupWithEnv(t, nil)
}

func newSwitchPullSetupWithEnv(t *testing.T, env []string) switchPullSetup {
	t.Helper()

	_, runtimes, cli, _ := characterizationFixture(t, environments.DefaultEnvironmentName)

	const baseImage = "alpine:3.20"

	test_helper.EnsurePulled(t, cli, baseImage)

	name := characterizationName("switch-pull")
	networkName := name + "-net"
	characterizationNetwork(t, cli, networkName)

	sleepCfg := func() *container.Config {
		return &container.Config{Image: baseImage, Entrypoint: []string{"sleep"}, Cmd: []string{"300"}}
	}

	oldRootName := name + "-old"
	oldNetCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{networkName: {}},
	}
	oldRootHost := &container.HostConfig{NetworkMode: container.NetworkMode(networkName)}
	oldRoot := characterizationContainer(t, cli, oldRootName, sleepCfg(), oldRootHost, oldNetCfg)

	newRootName := name + "-new"
	newRootCfg := sleepCfg()

	newRootCfg.Env = env

	newRoot := characterizationContainer(t, cli, newRootName, newRootCfg, oldRootHost, nil)

	memberName := name + "-svc"
	memberHost := &container.HostConfig{
		NetworkMode: container.NetworkMode("container:" + oldRoot.ID),
	}
	member := characterizationContainer(t, cli, memberName, sleepCfg(), memberHost, nil)

	payload := &velez_api.RegisterContainerTaskPayload{
		Environment:               environments.DefaultEnvironmentName,
		ServiceName:               name,
		ContainerName:             memberName,
		ContainerId:               member.ID,
		RootContainerId:           newRoot.ID,
		RootContainerName:         newRootName,
		PreviousRootContainerId:   oldRoot.ID,
		PreviousRootContainerName: oldRootName,
		SidecarContainerNames:     []string{oldRootName, memberName},
	}

	return switchPullSetup{
		runtimes:   runtimes,
		cli:        cli,
		payload:    payload,
		memberName: memberName,
		oldRoot:    oldRoot,
		newRoot:    newRoot,
		member:     member,
	}
}

func Test_SwitchRoot_PullsUnpulledTargetImage(t *testing.T) {
	t.Parallel()

	setup := newSwitchPullSetup(t)
	ctx := t.Context()

	chosenTag := ""

	for _, candidate := range []string{"3.19", "3.21", "3.22", "3.23", "3.17"} {
		_, err := setup.cli.ImageInspect(ctx, "alpine:"+candidate)
		if cerrdefs.IsNotFound(err) {
			chosenTag = candidate

			break
		}
	}

	if chosenTag == "" {
		for _, candidate := range []string{"3.19", "3.21", "3.22", "3.23", "3.17"} {
			_, removeErr := setup.cli.ImageRemove(ctx, "alpine:"+candidate, image.RemoveOptions{})
			if removeErr == nil {
				chosenTag = candidate

				break
			}
		}
	}

	require.NotEmpty(t, chosenTag, "expected at least one removable alpine tag to test pulling")

	targetImage := "alpine"

	setup.payload.TargetImage = &targetImage
	setup.payload.ImageTag = &chosenTag

	job := newSwitchRootJob(setup.runtimes, setup.payload)
	err := job.Do(ctx)
	require.NoError(t, err)

	expectedImage, err := resolveImage("alpine:3.20", targetImage, chosenTag)
	require.NoError(t, err)

	updated, err := setup.cli.ContainerInspect(ctx, setup.memberName)
	require.NoError(t, err)
	require.Equal(t, expectedImage, updated.Config.Image)

	_, err = setup.cli.ImageInspect(ctx, expectedImage)
	require.NoError(t, err)
}

func Test_SwitchRoot_PullFailureLeavesOriginalsUntouched(t *testing.T) {
	t.Parallel()

	setup := newSwitchPullSetup(t)
	ctx := t.Context()

	targetImage := "alpine"
	missingTag := "definitely-missing-tag-0x9z"

	setup.payload.TargetImage = &targetImage
	setup.payload.ImageTag = &missingTag

	job := newSwitchRootJob(setup.runtimes, setup.payload)
	err := job.Do(ctx)
	require.Error(t, err)

	for name, wantID := range map[string]string{
		setup.oldRoot.Name[1:]: setup.oldRoot.ID,
		setup.newRoot.Name[1:]: setup.newRoot.ID,
		setup.memberName:       setup.member.ID,
	} {
		current, inspectErr := setup.cli.ContainerInspect(ctx, name)
		require.NoError(t, inspectErr)
		require.Equal(t, wantID, current.ID)

		_, backupErr := setup.cli.ContainerInspect(ctx, name+sidecarBackupSuffix)
		require.True(t, cerrdefs.IsNotFound(backupErr))
	}
}

func Test_TailscaleContainer(t *testing.T) {
	cases := []struct {
		name   string
		config *container.Config
		want   bool
	}{
		{"image", &container.Config{Image: "TAILSCALE/tailscale:latest"}, true},
		{"hostname", &container.Config{Image: "busybox", Env: []string{"TS_HOSTNAME=test"}}, true},
		{"auth key", &container.Config{Env: []string{"TS_AUTHKEY=key"}}, true},
		{"database", &container.Config{Image: "postgres:16"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { require.Equal(t, tc.want, isTailscaleContainer(tc.config)) })
	}
}

func Test_TailscaleLoginServer(t *testing.T) {
	cases := []struct {
		name string
		env  []string
		want string
	}{
		{"equals", []string{"TS_EXTRA_ARGS=--login-server=https://example.com/"}, "https://example.com"},
		{"separate", []string{"TS_EXTRA_ARGS=--other --login-server https://example.com/"}, "https://example.com"},
		{"default", nil, "https://controlplane.tailscale.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &container.Config{Env: tc.env}
			require.Equal(t, tc.want, tailscaleLoginServer(cfg))
		})
	}
}

func Test_SwitchRoot_TailscalePreflightLeavesOriginals(t *testing.T) {
	t.Parallel()

	env := []string{"TS_HOSTNAME=ts-test", "TS_EXTRA_ARGS=--login-server=http://127.0.0.1:1"}
	setup := newSwitchPullSetupWithEnv(t, env)
	ctx := t.Context()
	job := newSwitchRootJob(setup.runtimes, setup.payload)
	err := job.Do(ctx)
	require.Error(t, err)

	err = job.Rollback(ctx)
	require.NoError(t, err)

	originals := map[string]string{
		setup.oldRoot.Name[1:]: setup.oldRoot.ID,
		setup.newRoot.Name[1:]: setup.newRoot.ID,
		setup.memberName:       setup.member.ID,
	}
	for name, id := range originals {
		current, inspectErr := setup.cli.ContainerInspect(ctx, name)
		require.NoError(t, inspectErr)
		require.Equal(t, id, current.ID)
		require.True(t, current.State.Running)
	}
}

func Test_SwitchRoot_TailscaleGateRollsBack(t *testing.T) {
	t.Parallel()

	serverName := characterizationName("switch-login")
	env := []string{"TS_HOSTNAME=ts-test", "TS_EXTRA_ARGS=--login-server=http://" + serverName + ":8080"}
	setup := newSwitchPullSetupWithEnv(t, env)
	serverCmd := "while true; do printf 'HTTP/1.1 200 OK\\r\\nContent-Length: 2\\r\\nConnection: close\\r\\n\\r\\nok' | " +
		"nc -w 2 -l -p 8080; done"
	serverConfig := &container.Config{Image: "alpine:3.20", Entrypoint: []string{"sh", "-c"}, Cmd: []string{serverCmd}}
	serverHost := &container.HostConfig{NetworkMode: setup.oldRoot.HostConfig.NetworkMode}
	characterizationContainer(t, setup.cli, serverName, serverConfig, serverHost, nil)

	ctx := t.Context()
	job := newSwitchRootJob(setup.runtimes, setup.payload)

	job.healthTimeout = 4 * time.Second
	job.healthInterval = 500 * time.Millisecond

	err := job.Do(ctx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "being rolled back")
	require.Empty(t, setup.payload.GetSwitchedServiceContainerId())

	err = job.Rollback(ctx)
	require.NoError(t, err)

	for _, original := range []container.InspectResponse{setup.oldRoot, setup.newRoot, setup.member} {
		name := original.Name[1:]
		current, inspectErr := setup.cli.ContainerInspect(ctx, name)
		require.NoError(t, inspectErr)
		require.Equal(t, original.ID, current.ID)
		require.Equal(t, original.HostConfig.NetworkMode, current.HostConfig.NetworkMode)

		_, backupErr := setup.cli.ContainerInspect(ctx, name+sidecarBackupSuffix)
		require.True(t, cerrdefs.IsNotFound(backupErr))
	}
}
