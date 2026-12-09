package jobs

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func characterizationFixture(t *testing.T,
	environment string) (service.ContainerService,
	container_runtime.RuntimeResolver,
	client.APIClient,
	node_clients.NodeClients) {
	t.Helper()

	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "state.json")

	nodes, err := node_clients.NewNodeClients(t.Context(), cfg)
	require.NoError(t, err)

	cli := nodes.Docker().Client()
	envs := environments.NewStatic([]string{environment}, "")
	provider := staticEnvironmentsProvider{envs: envs}
	runtimes := container_runtime.NewResolver(cli, nodes.Docker().Host(), nil, provider)
	containers := container_manager.New(nodes, runtimes, nil, nil, nil, 0)

	return containers, runtimes, cli, nodes
}

func characterizationName(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8]
}

func characterizationContainer(t *testing.T,
	cli client.APIClient,
	name string,
	config *container.Config,
	host *container.HostConfig,
	networking *network.NetworkingConfig) container.InspectResponse {
	t.Helper()

	ctx := t.Context()
	created, err := cli.ContainerCreate(ctx, config, host, networking, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name)
		test_helper.RemoveContainer(t, cli, name+sidecarBackupSuffix)
	})

	options := container.StartOptions{}

	err = cli.ContainerStart(ctx, created.ID, options)
	require.NoError(t, err)

	info, err := cli.ContainerInspect(ctx, created.ID)
	require.NoError(t, err)

	return info
}

func characterizationCustomAliases(info container.InspectResponse, networkName string) []string {
	var aliases []string

	name := strings.TrimPrefix(info.Name, "/")

	for _, alias := range info.NetworkSettings.Networks[networkName].Aliases {
		if alias != "" && alias != name && !strings.HasPrefix(info.ID, alias) {
			aliases = append(aliases, alias)
		}
	}

	return aliases
}

func characterizationMount(t *testing.T, info container.InspectResponse, mountType mount.Type, source, target string) {
	t.Helper()

	for _, point := range info.Mounts {
		if point.Type == mountType && point.Destination == target && (point.Source == source || point.Name == source) {
			require.True(t, point.RW)

			return
		}
	}

	t.Fatalf("mount %s (%s) at %s missing from %+v", source, mountType, target, info.Mounts)
}

func characterizationNetwork(t *testing.T, cli client.APIClient, name string) {
	t.Helper()

	options := network.CreateOptions{Driver: defaultBridgeNetwork}
	created, err := cli.NetworkCreate(t.Context(), name, options)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cli.NetworkRemove(context.Background(), created.ID)
	})
}

func Test_RecreateCharacterization_Sidecars(t *testing.T) {
	t.Parallel()

	_, runtimes, cli, _ := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-sidecar")
	rootName := name + "-root"
	oldRootName := name + "-old-root"
	volume := name + "-volume"
	bindPath := t.TempDir()
	t.Cleanup(func() { _ = cli.VolumeRemove(context.Background(), volume, true) })

	config := &container.Config{Image: test_helper.HelloWorldAppImage}
	root := characterizationContainer(t, cli, rootName, config, &container.HostConfig{}, nil)
	oldRoot := characterizationContainer(t, cli, oldRootName, config, &container.HostConfig{}, nil)
	sideConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{containerSleepCommand},
		Cmd:        []string{containerSleepDuration},
		Env:        []string{"CHARACTERIZATION=sidecar"},
		Labels:     map[string]string{testCustomLabel: "sidecar"}}
	sideHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + oldRoot.ID),
		Binds: []string{volume + ":/data",
			bindPath + ":/bind"}}
	before := characterizationContainer(t, cli, name, sideConfig, sideHost, nil)
	payload := &velez_api.RegisterContainerTaskPayload{Environment: environments.DefaultEnvironmentName,
		ServiceName:           name,
		ContainerName:         rootName,
		SidecarContainerNames: []string{name}}
	job := newRecreateSidecarsJob(runtimes, registerSidecarGroup{payload: payload})
	err := job.Do(t.Context())
	require.NoError(t, err)

	after, err := cli.ContainerInspect(t.Context(), name)
	require.NoError(t, err)
	require.NotEqual(t, before.ID, after.ID)
	require.Equal(t, "container:"+root.ID, string(after.HostConfig.NetworkMode))
	require.Equal(t, before.Config.Image, after.Config.Image)
	require.Contains(t, after.Config.Env, "CHARACTERIZATION=sidecar")
	require.Equal(t, "sidecar", after.Config.Labels[testCustomLabel])
	require.Contains(t, after.Config.Labels, labels.Sidecar)
	characterizationMount(t, after, mount.TypeVolume, volume, "/data")
	characterizationMount(t, after, mount.TypeBind, bindPath, "/bind")
	require.Empty(t, after.HostConfig.PortBindings)

	unchanged, err := cli.ContainerInspect(t.Context(), rootName)
	require.NoError(t, err)
	require.Equal(t, root.ID, unchanged.ID)
	require.True(t, unchanged.State.Running)
}

func Test_RecreateCharacterization_SwitchRoot(t *testing.T) {
	t.Parallel()

	_, runtimes, cli, _ := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-switch")
	networkName := name + "-network"
	secondNetwork := name + "-second"

	characterizationNetwork(t, cli, networkName)
	characterizationNetwork(t, cli, secondNetwork)

	volume := name + "-volume"
	bindPath := t.TempDir()
	t.Cleanup(func() { _ = cli.VolumeRemove(context.Background(), volume, true) })

	port := nat.Port("8080/tcp")
	rootConfig := &container.Config{Image: test_helper.HelloWorldAppImage, ExposedPorts: nat.PortSet{port: {}}}
	rootHost := &container.HostConfig{NetworkMode: container.NetworkMode(networkName),
		PortBindings: nat.PortMap{port: {{HostIP: s3LoopbackHost}}}}
	endpoint := &network.EndpointSettings{Aliases: []string{"character-switch-alias"}}
	networking := &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{networkName: endpoint}}
	oldRoot := characterizationContainer(t, cli, name+"-old", rootConfig, rootHost, networking)
	secondEndpoint := &network.EndpointSettings{}
	err := cli.NetworkConnect(t.Context(), secondNetwork, oldRoot.ID, secondEndpoint)
	require.NoError(t, err)

	oldRoot, err = cli.ContainerInspect(t.Context(), oldRoot.ID)
	require.NoError(t, err)
	require.Empty(t, characterizationCustomAliases(oldRoot, secondNetwork))

	memberConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{containerSleepCommand},
		Cmd:        []string{containerSleepDuration},
		Env:        []string{"CHARACTERIZATION=member"},
		Labels:     map[string]string{testCustomLabel: "member"}}
	memberHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + oldRoot.ID),
		Binds: []string{volume + ":/data",
			bindPath + ":/bind"}}
	memberName := name + "-member"
	member := characterizationContainer(t, cli, memberName, memberConfig, memberHost, nil)
	payload := &velez_api.RegisterContainerTaskPayload{Environment: environments.DefaultEnvironmentName,
		ServiceName:               name,
		ContainerName:             memberName,
		ContainerId:               member.ID,
		PreviousRootContainerId:   oldRoot.ID,
		PreviousRootContainerName: name + "-old"}
	job := newSwitchRootJob(runtimes, payload)

	err = job.Do(t.Context())
	require.NoError(t, err)

	newRoot, err := cli.ContainerInspect(t.Context(), memberName)
	require.NoError(t, err)
	require.NotEqual(t, member.ID, newRoot.ID)
	require.Equal(t, member.Config.Image, newRoot.Config.Image)
	require.Contains(t, newRoot.Config.Env, "CHARACTERIZATION=member")
	require.Equal(t, "member", newRoot.Config.Labels[testCustomLabel])
	characterizationMount(t, newRoot, mount.TypeVolume, volume, "/data")
	characterizationMount(t, newRoot, mount.TypeBind, bindPath, "/bind")
	require.Equal(t, oldRoot.NetworkSettings.Ports[port], newRoot.NetworkSettings.Ports[port])
	require.Contains(t, newRoot.NetworkSettings.Networks, networkName)
	require.Contains(t, newRoot.NetworkSettings.Networks[networkName].Aliases, "character-switch-alias")
	require.Contains(t, newRoot.NetworkSettings.Networks, secondNetwork)
	require.NotContains(t, newRoot.NetworkSettings.Networks[secondNetwork].Aliases, "character-switch-alias")
	require.Contains(t, newRoot.NetworkSettings.Networks[secondNetwork].Aliases, name+"-old")

	oldMember, err := cli.ContainerInspect(t.Context(), name+"-old")
	require.NoError(t, err)
	require.Equal(t, "container:"+newRoot.ID, string(oldMember.HostConfig.NetworkMode))
}

func Test_RecreateCharacterization_UpgradeRollback(t *testing.T) {
	t.Parallel()

	service, runtimes, cli, nodeClients := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-upgrade")
	targetImage := "nginx:1.25"
	test_helper.EnsurePulled(t, cli, targetImage)

	networkName := name + "-network"
	secondNetwork := name + "-second"

	characterizationNetwork(t, cli, networkName)
	characterizationNetwork(t, cli, secondNetwork)

	volume := name + "-volume"
	bindPath := t.TempDir()
	t.Cleanup(func() { _ = cli.VolumeRemove(context.Background(), volume, true) })

	config := &container.Config{Image: test_helper.HelloWorldAppImage,
		Env:    []string{"CHARACTERIZATION=upgrade"},
		Labels: map[string]string{testCustomLabel: "upgrade"}}
	host := &container.HostConfig{Binds: []string{volume + ":/data", bindPath + ":/bind"}}
	endpoint := &network.EndpointSettings{Aliases: []string{"character-upgrade-alias"}}
	old := characterizationContainer(t, cli, name, config, host, nil)
	err := cli.NetworkConnect(t.Context(), networkName, old.ID, endpoint)
	require.NoError(t, err)

	secondEndpoint := &network.EndpointSettings{}

	err = cli.NetworkConnect(t.Context(), secondNetwork, old.ID, secondEndpoint)
	require.NoError(t, err)

	payload := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: &velez_api.UpgradeSmerd_Request{Name: name,
		Image:       targetImage,
		Environment: environments.DefaultEnvironmentName}}
	capture := &captureOldContainerJob{containerService: service, runtimes: runtimes, upgradeReq: payload, ctx: payload}

	err = capture.Do(t.Context())
	require.NoError(t, err)
	require.Equal(t, old.ID, payload.GetOldContainerId())
	require.Equal(t, "upgrade", payload.GetRequest().GetEnv()["CHARACTERIZATION"])
	require.Equal(t, "upgrade", payload.GetRequest().GetLabels()[testCustomLabel])
	require.Len(t, payload.GetRequest().GetSettings().GetNetwork(), 2)

	pause := &pauseOldContainerJob{dockerAPI: cli, runtimes: runtimes, req: payload, ctx: payload, stopOldFirst: true}

	err = pause.Do(t.Context())
	require.NoError(t, err)

	create := &renamingCreateContainerJob{nodeClients: nodeClients,
		runtimes: runtimes,
		req:      payload,
		ctx:      payload,
		newName:  characterizationUpgradeName}

	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, name+newContainerSuffix) })

	err = create.Do(t.Context())
	require.NoError(t, err)

	options := container.StartOptions{}

	err = cli.ContainerStart(t.Context(), payload.GetContainerId(), options)
	require.NoError(t, err)

	replacement, err := cli.ContainerInspect(t.Context(), payload.GetContainerId())
	require.NoError(t, err)
	require.Equal(t, targetImage, replacement.Config.Image)
	require.NotEqual(t, old.Image, replacement.Image)
	require.Contains(t, replacement.Config.Env, "CHARACTERIZATION=upgrade")
	require.Equal(t, "upgrade", replacement.Config.Labels[testCustomLabel])
	require.Contains(t, replacement.NetworkSettings.Networks, networkName)
	require.Contains(t, replacement.NetworkSettings.Networks[networkName].Aliases, "character-upgrade-alias")
	require.Contains(t, replacement.NetworkSettings.Networks, secondNetwork)
	require.Empty(t, characterizationCustomAliases(replacement, secondNetwork))
	characterizationMount(t, replacement, mount.TypeVolume, volume, "/data")
	characterizationMount(t, replacement, mount.TypeBind, bindPath, "/bind")

	err = create.Rollback(t.Context())
	require.NoError(t, err)

	err = pause.Rollback(t.Context())
	require.NoError(t, err)

	restored, err := cli.ContainerInspect(t.Context(), old.ID)
	require.NoError(t, err)
	require.True(t, restored.State.Running)
	require.Contains(t, restored.NetworkSettings.Networks, networkName)
	require.Contains(t, restored.NetworkSettings.Networks[networkName].Aliases, "character-upgrade-alias")
	require.Contains(t, restored.NetworkSettings.Networks, secondNetwork)
}

func characterizationUpgradeName(name string) string {
	return name + newContainerSuffix
}

func Test_RecreateCharacterization_UpgradeMemberNamespace(t *testing.T) {
	t.Parallel()

	service, runtimes, cli, nodeClients := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-upgrade-member")
	rootConfig := &container.Config{Image: test_helper.HelloWorldAppImage}
	root := characterizationContainer(t, cli, name+"-root", rootConfig, &container.HostConfig{}, nil)
	memberConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{containerSleepCommand},
		Cmd:        []string{containerSleepDuration}}
	memberHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + root.ID)}
	member := characterizationContainer(t, cli, name, memberConfig, memberHost, nil)
	payload := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: &velez_api.UpgradeSmerd_Request{Name: name,
		Image:       test_helper.HelloWorldAppImage,
		Environment: environments.DefaultEnvironmentName},
		StopOldFirst: true}
	handler := NewUpgradeSmerdHandler(nodeClients, service, nil, runtimes, nil)
	jobs := handler.BuildJobs(payload)
	steps := []string{stepCaptureOldContainer,
		stepDiscoverSidecars,
		stepPauseOldContainer,
		stepCreateFinalContainer,
		stepStartFinalContainer}
	selected := make(map[string]Job)

	for _, candidate := range jobs {
		selected[candidate.Name] = candidate.Job
	}

	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, name+newContainerSuffix) })

	for _, step := range steps {
		require.NotNil(t, selected[step], step)

		err := selected[step].Do(t.Context())
		require.NoError(t, err, step)
	}

	require.Equal(t, member.ID, payload.GetOldContainerId())

	replacement, err := cli.ContainerInspect(t.Context(), payload.GetContainerId())
	require.NoError(t, err)
	require.Equal(t, "container:"+root.ID, string(replacement.HostConfig.NetworkMode))

	stillRoot, err := cli.ContainerInspect(t.Context(), name+"-root")
	require.NoError(t, err)
	require.Equal(t, root.ID, stillRoot.ID)
	require.True(t, stillRoot.State.Running)

	create, ok := selected[stepCreateFinalContainer].(RollbackableJob)
	require.True(t, ok)

	err = create.Rollback(t.Context())
	require.NoError(t, err)

	pause, ok := selected[stepPauseOldContainer].(RollbackableJob)
	require.True(t, ok)

	err = pause.Rollback(t.Context())
	require.NoError(t, err)
}

func Test_RecreateCharacterization_UpgradeRecreatesSidecar(t *testing.T) {
	t.Parallel()

	service, runtimes, cli, nodeClients := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-upgrade-group")
	networkName := name + "-network"
	secondNetwork := name + "-second"

	characterizationNetwork(t, cli, networkName)
	characterizationNetwork(t, cli, secondNetwork)

	rootConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Labels: map[string]string{labels.VervServiceLabel: name}}
	rootHost := &container.HostConfig{NetworkMode: container.NetworkMode(networkName)}
	rootEndpoint := &network.EndpointSettings{Aliases: []string{"root-custom-alias"}}
	rootNetworking := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{networkName: rootEndpoint},
	}
	root := characterizationContainer(t, cli, name, rootConfig, rootHost, rootNetworking)
	secondEndpoint := &network.EndpointSettings{Aliases: []string{"root-second-alias"}}
	err := cli.NetworkConnect(t.Context(), secondNetwork, root.ID, secondEndpoint)
	require.NoError(t, err)

	memberConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{containerSleepCommand},
		Cmd:        []string{containerSleepDuration},
		Env:        []string{"CHARACTERIZATION=sidecar"}}
	memberHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + root.ID)}
	memberName := name + "-sidecar"
	member := characterizationContainer(t, cli, memberName, memberConfig, memberHost, nil)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name+newContainerSuffix)
		test_helper.RemoveContainer(t, cli, name+replacedContainerSuffix)
	})

	payload := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: &velez_api.UpgradeSmerd_Request{Name: name,
		Image:       test_helper.HelloWorldAppImage,
		Environment: environments.DefaultEnvironmentName},
		StopOldFirst: true}
	handler := NewUpgradeSmerdHandler(nodeClients, service, nil, runtimes, nil)
	jobs := handler.BuildJobs(payload)
	steps := []string{stepCaptureOldContainer,
		stepDiscoverSidecars,
		stepPauseOldContainer,
		stepCreateFinalContainer,
		stepStartFinalContainer,
		stepRenameOldContainer,
		stepDropOldContainer,
		stepRenameNewContainer,
		stepRecreateSidecars}

	for _, step := range steps {
		var selected Job

		for _, candidate := range jobs {
			if candidate.Name == step {
				selected = candidate.Job

				break
			}
		}

		require.NotNil(t, selected, step)

		err = selected.Do(t.Context())
		require.NoError(t, err, step)
	}

	newRoot, err := cli.ContainerInspect(t.Context(), name)
	require.NoError(t, err)
	require.NotEqual(t, root.ID, newRoot.ID)
	require.Contains(t, newRoot.NetworkSettings.Networks[networkName].Aliases, "root-custom-alias")
	require.Contains(t, newRoot.NetworkSettings.Networks[secondNetwork].Aliases, "root-second-alias")

	newMember, err := cli.ContainerInspect(t.Context(), memberName)
	require.NoError(t, err)
	require.NotEqual(t, member.ID, newMember.ID)
	require.Equal(t, "container:"+newRoot.ID, string(newMember.HostConfig.NetworkMode))
	require.Contains(t, newMember.Config.Env, "CHARACTERIZATION=sidecar")
}

func Test_RecreateCharacterization_SidecarFailureRollback(t *testing.T) {
	t.Parallel()

	_, runtimes, cli, _ := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-sidecar-rollback")
	config := &container.Config{Image: test_helper.HelloWorldAppImage}
	root := characterizationContainer(t, cli, name+"-root", config, &container.HostConfig{}, nil)
	oldRoot := characterizationContainer(t, cli, name+"-old-root", config, &container.HostConfig{}, nil)
	host := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + oldRoot.ID)}
	sidecarConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{containerSleepCommand},
		Cmd:        []string{containerSleepDuration}}
	original := characterizationContainer(t, cli, name, sidecarConfig, host, nil)
	payload := &velez_api.RegisterContainerTaskPayload{Environment: environments.DefaultEnvironmentName,
		ServiceName:   name,
		ContainerName: name + "-root",
		SidecarContainerNames: []string{name,
			name + "-missing"}}
	job := newRecreateSidecarsJob(runtimes, registerSidecarGroup{payload: payload})
	err := job.Do(t.Context())
	require.Error(t, err)

	replacement, err := cli.ContainerInspect(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, "container:"+root.ID, string(replacement.HostConfig.NetworkMode))

	err = job.Rollback(t.Context())
	require.NoError(t, err)

	restored, err := cli.ContainerInspect(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, original.ID, restored.ID)
	require.True(t, restored.State.Running)
	require.Equal(t, "container:"+oldRoot.ID, string(restored.HostConfig.NetworkMode))
}

func Test_RecreateCharacterization_UpgradeProbeFailureRollback(t *testing.T) {
	t.Parallel()

	_, runtimes, cli, nodeClients := characterizationFixture(t, environments.DefaultEnvironmentName)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	name := characterizationName("character-upgrade-probe")
	config := &container.Config{Image: test_helper.HelloWorldAppImage}
	old := characterizationContainer(t, cli, name, config, &container.HostConfig{}, nil)
	probeTarget := &velez_api.Probe_ExecTarget{Command: "exit 1"}
	readiness := &velez_api.Probe{Type: velez_api.Probe_EXEC,
		IntervalSecond: 1,
		Retries:        1,
		Target:         &velez_api.Probe_ExecTarget_{ExecTarget: probeTarget}}
	request := &velez_api.CreateSmerd_Request{Name: name,
		ImageName:      test_helper.HelloWorldAppImage,
		Environment:    environments.DefaultEnvironmentName,
		Settings:       &velez_api.Container_Settings{},
		ReadinessProbe: readiness}
	payload := &velez_api.UpgradeSmerdTaskPayload{Request: request, OldContainerId: &old.ID}
	pause := &pauseOldContainerJob{dockerAPI: cli, runtimes: runtimes, req: payload, ctx: payload, stopOldFirst: true}
	err := pause.Do(t.Context())
	require.NoError(t, err)

	isPreserved := false
	create := &renamingCreateContainerJob{nodeClients: nodeClients,
		runtimes:           runtimes,
		req:                payload,
		ctx:                payload,
		newName:            characterizationUpgradeName,
		preserveOnRollback: &isPreserved}

	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, name+newContainerSuffix) })

	err = create.Do(t.Context())
	require.NoError(t, err)

	options := container.StartOptions{}

	err = cli.ContainerStart(t.Context(), payload.GetContainerId(), options)
	require.NoError(t, err)

	probe := &probeGateJob{dockerAPI: cli, req: payload, ctx: payload, preserveReplacement: &isPreserved}

	err = probe.Do(t.Context())
	require.Error(t, err)
	require.True(t, isPreserved)

	err = create.Rollback(t.Context())
	require.NoError(t, err)

	_, err = cli.ContainerInspect(t.Context(), payload.GetContainerId())
	require.NoError(t, err)

	err = pause.Rollback(t.Context())
	require.NoError(t, err)

	restored, err := cli.ContainerInspect(t.Context(), old.ID)
	require.NoError(t, err)
	require.True(t, restored.State.Running)
}

func Test_RecreateCharacterization_UpgradePublishedPort(t *testing.T) {
	t.Parallel()

	environment := characterizationName("characterports")
	service, runtimes, cli, nodeClients := characterizationFixture(t, environment)
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	runtime, err := runtimes.Runtime(t.Context(), environment)
	require.NoError(t, err)

	err = runtime.CreateNetwork(t.Context(), env.VervNetwork)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.NetworkRemove(context.Background(), env.VervNetwork+"_"+environment) })

	name := characterizationName("character-port-app")
	port := nat.Port("8080/tcp")
	config := &container.Config{Image: test_helper.HelloWorldAppImage, ExposedPorts: nat.PortSet{port: {}}}
	host := &container.HostConfig{PortBindings: nat.PortMap{port: {{HostIP: s3LoopbackHost}}}}
	createRequest := container_runtime.ContainerCreateRequest{ContainerName: name,
		Config:     &container_runtime.ContainerConfig{Config: config},
		HostConfig: &container_runtime.HostConfig{HostConfig: host}}
	original, err := runtime.ContainerCreate(t.Context(), createRequest)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, cli, name+newContainerSuffix+"_"+environment)
		test_helper.RemoveContainer(t, cli, original.ID)
	})

	options := container.StartOptions{}

	err = cli.ContainerStart(t.Context(), original.ID, options)
	require.NoError(t, err)

	before, err := cli.ContainerInspect(t.Context(), original.ID)
	require.NoError(t, err)

	payload := &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: &velez_api.UpgradeSmerd_Request{Name: name,
		Image:       test_helper.HelloWorldAppImage,
		Environment: environment}}
	capture := &captureOldContainerJob{containerService: service, runtimes: runtimes, upgradeReq: payload, ctx: payload}

	err = capture.Do(t.Context())
	require.NoError(t, err)
	require.NotEmpty(t, payload.GetRequest().GetSettings().GetPorts())

	checkpoint, err := json.Marshal(payload)
	require.NoError(t, err)

	resumed := &velez_api.UpgradeSmerdTaskPayload{}

	err = json.Unmarshal(checkpoint, resumed)
	require.NoError(t, err)
	require.NotEmpty(t, resumed.GetRecreateSource())

	payload = resumed

	manager := nodeClients.PortManager()
	pause := &pauseOldContainerJob{dockerAPI: cli,
		runtimes:     runtimes,
		portManager:  manager,
		req:          payload,
		ctx:          payload,
		stopOldFirst: true}

	err = pause.Do(t.Context())
	require.NoError(t, err)

	create := &renamingCreateContainerJob{nodeClients: nodeClients,
		runtimes: runtimes,
		req:      payload,
		ctx:      payload,
		newName:  characterizationUpgradeName}

	err = create.Do(t.Context())
	require.NoError(t, err)

	err = cli.ContainerStart(t.Context(), payload.GetContainerId(), options)
	require.NoError(t, err)

	after, err := cli.ContainerInspect(t.Context(), payload.GetContainerId())
	require.NoError(t, err)
	require.NotEmpty(t, after.NetworkSettings.Ports[port])
	require.Equal(t, before.NetworkSettings.Ports[port][0].HostPort, after.NetworkSettings.Ports[port][0].HostPort)
	require.Equal(t, s3LoopbackHost, after.NetworkSettings.Ports[port][0].HostIP)

	err = create.Rollback(t.Context())
	require.NoError(t, err)

	err = pause.Rollback(t.Context())
	require.NoError(t, err)
}
