package container_runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/tests/test_helper"
)

func characterizationRuntimeAliases(info container.InspectResponse, networkName string) []string {
	var aliases []string

	name := strings.TrimPrefix(info.Name, "/")

	for _, alias := range info.NetworkSettings.Networks[networkName].Aliases {
		if alias != "" && alias != name && !strings.HasPrefix(info.ID, alias) {
			aliases = append(aliases, alias)
		}
	}

	return aliases
}

func characterizationRuntimeMount(t *testing.T,
	info container.InspectResponse,
	mountType mount.Type,
	source,
	target string) {
	t.Helper()

	for _, point := range info.Mounts {
		if point.Type == mountType && point.Destination == target && (point.Source == source || point.Name == source) {
			require.True(t, point.RW)

			return
		}
	}

	t.Fatalf("mount %s (%s) at %s missing from %+v", source, mountType, target, info.Mounts)
}

const (
	recreatePortBindMaxAttempts = 5
)

// createAndStartWithPortRetry creates and starts a container whose empty
// HostPort makes Docker pick an ephemeral port; on a busy CI runner that pick
// can race with another listener, so an "address already in use" start failure
// removes the container and retries with a fresh ephemeral pick.
func createAndStartWithPortRetry(t *testing.T,
	ctx context.Context,
	api client.APIClient,
	config *container.Config,
	hostConfig *container.HostConfig,
	networking *network.NetworkingConfig,
	name string,
	startOptions container.StartOptions) string {
	t.Helper()

	var lastErr error

	for range recreatePortBindMaxAttempts {
		created, err := api.ContainerCreate(ctx, config, hostConfig, networking, nil, name)
		require.NoError(t, err)

		err = api.ContainerStart(ctx, created.ID, startOptions)
		if err == nil {
			return created.ID
		}

		lastErr = err

		if !strings.Contains(err.Error(), "address already in use") {
			require.NoError(t, err)
		}

		test_helper.RemoveContainer(t, api, created.ID)
	}

	require.NoError(t, lastErr)

	return ""
}

func Test_RecreateCharacterization_Replacement(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api := test_helper.NewRealDockerAPI(t)
	runtime := newLabelRuntime(api, "", nil)
	name := test_helper.UniqueName(t, "recreate-characterization")
	networkName := name + "-network"
	secondNetwork := name + "-second"
	volume := name + "-volume"
	bindPath := t.TempDir()
	test_helper.EnsurePulled(t, api, test_helper.HelloWorldAppImage)

	networkOptions := network.CreateOptions{Driver: "bridge"}
	createdNetwork, err := api.NetworkCreate(ctx, networkName, networkOptions)

	var originalId string

	require.NoError(t, err)
	t.Cleanup(func() { _ = api.NetworkRemove(context.Background(), createdNetwork.ID) })

	second, err := api.NetworkCreate(ctx, secondNetwork, networkOptions)
	require.NoError(t, err)
	t.Cleanup(func() { _ = api.NetworkRemove(context.Background(), second.ID) })
	t.Cleanup(func() {
		cleanupCtx := context.Background()

		test_helper.RemoveContainer(t, api, name+"-member")
		test_helper.RemoveContainer(t, api, name)

		if originalId != "" {
			test_helper.RemoveContainer(t, api, backupContainerName(originalId))
		}

		_ = api.VolumeRemove(cleanupCtx, volume, true)
	})

	port := nat.Port("8080/tcp")
	config := &container.Config{
		Image:        test_helper.HelloWorldAppImage,
		Env:          []string{"CHARACTERIZATION=value"},
		Labels:       map[string]string{"characterization": "value"},
		ExposedPorts: nat.PortSet{port: {}},
	}
	hostConfig := &container.HostConfig{
		NetworkMode:  container.NetworkMode(networkName),
		Binds:        []string{volume + ":/data", bindPath + ":/bind"},
		PortBindings: nat.PortMap{port: []nat.PortBinding{{HostIP: "127.0.0.1"}}},
	}
	endpoint := &network.EndpointSettings{Aliases: []string{"characterization-alias"}}
	networking := &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{networkName: endpoint}}

	startOptions := container.StartOptions{}

	originalId = createAndStartWithPortRetry(t, ctx, api, config, hostConfig, networking, name, startOptions)

	secondEndpoint := &network.EndpointSettings{}

	err = api.NetworkConnect(ctx, secondNetwork, originalId, secondEndpoint)
	require.NoError(t, err)

	memberConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{"sleep"},
		Cmd:        []string{"300"},
		Env:        []string{"MEMBER=value"}}
	memberHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + originalId)}
	member, err := api.ContainerCreate(ctx, memberConfig, memberHost, nil, nil, name+"-member")
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, api, backupContainerName(member.ID)) })

	err = api.ContainerStart(ctx, member.ID, startOptions)
	require.NoError(t, err)

	before, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.Empty(t, characterizationRuntimeAliases(before, secondNetwork))

	err = runtime.ReplaceContainerMounts(ctx, before, nil)
	require.NoError(t, err)

	after, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.NotEqual(t, before.ID, after.ID)
	require.True(t, after.State.Running)
	require.Equal(t, before.Config.Image, after.Config.Image)
	require.Contains(t, after.Config.Env, "CHARACTERIZATION=value")
	require.Equal(t, "value", after.Config.Labels["characterization"])
	characterizationRuntimeMount(t, after, mount.TypeVolume, volume, "/data")
	characterizationRuntimeMount(t, after, mount.TypeBind, bindPath, "/bind")
	require.Equal(t, before.NetworkSettings.Ports[port], after.NetworkSettings.Ports[port])
	require.Contains(t, after.NetworkSettings.Networks, networkName)
	require.Contains(t, after.NetworkSettings.Networks[networkName].Aliases, "characterization-alias")
	require.Contains(t, after.NetworkSettings.Networks, secondNetwork)
	require.Empty(t, characterizationRuntimeAliases(after, secondNetwork))

	replacedMember, err := api.ContainerInspect(ctx, name+"-member")
	require.NoError(t, err)
	require.NotEqual(t, member.ID, replacedMember.ID)
	require.Equal(t, "container:"+after.ID, string(replacedMember.HostConfig.NetworkMode))
	require.Contains(t, replacedMember.Config.Env, "MEMBER=value")
}

func Test_RecreateCharacterization_ReplaceSharedMember(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api := test_helper.NewRealDockerAPI(t)
	runtime := newLabelRuntime(api, "", nil)
	name := test_helper.UniqueName(t, "replace-shared-member")
	test_helper.EnsurePulled(t, api, test_helper.HelloWorldAppImage)

	config := &container.Config{Image: test_helper.HelloWorldAppImage}
	rootHost := &container.HostConfig{}
	root, err := api.ContainerCreate(ctx, config, rootHost, nil, nil, name+"-root")
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, api, root.ID) })

	startOptions := container.StartOptions{}

	err = api.ContainerStart(ctx, root.ID, startOptions)
	require.NoError(t, err)

	memberConfig := &container.Config{Image: test_helper.HelloWorldAppImage,
		Entrypoint: []string{"sleep"},
		Cmd:        []string{"300"},
		Env:        []string{"MEMBER=value"},
		Labels:     map[string]string{"member": "value"}}
	memberHost := &container.HostConfig{NetworkMode: container.NetworkMode("container:" + root.ID)}
	member, err := api.ContainerCreate(ctx, memberConfig, memberHost, nil, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		test_helper.RemoveContainer(t, api, name)
		test_helper.RemoveContainer(t, api, backupContainerName(member.ID))
	})

	err = api.ContainerStart(ctx, member.ID, startOptions)
	require.NoError(t, err)

	before, err := api.ContainerInspect(ctx, member.ID)
	require.NoError(t, err)

	err = runtime.ReplaceContainerMounts(ctx, before, nil)
	require.NoError(t, err)

	after, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.NotEqual(t, member.ID, after.ID)
	require.Equal(t, "container:"+root.ID, string(after.HostConfig.NetworkMode))
	require.Equal(t, before.Config.Image, after.Config.Image)
	require.Contains(t, after.Config.Env, "MEMBER=value")
	require.Equal(t, "value", after.Config.Labels["member"])

	unchanged, err := api.ContainerInspect(ctx, name+"-root")
	require.NoError(t, err)
	require.Equal(t, root.ID, unchanged.ID)
	require.True(t, unchanged.State.Running)
}
