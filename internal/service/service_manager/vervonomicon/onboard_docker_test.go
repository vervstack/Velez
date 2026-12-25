package vervonomicon

import (
	"context"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	onboardTestImage   = "alpine:3"
	onboardTestCommand = "sleep"
)

func TestOnboardFilesWithRealDocker(t *testing.T) {
	t.Parallel()

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })

	test_helper.EnsurePulled(t, cli, onboardTestImage)

	name := "onboard-diff-" + uuid.NewString()[:8]
	config := &container.Config{
		Image: onboardTestImage, Cmd: []string{onboardTestCommand, "300"},
		Env: []string{"DIFF_TEST=container", "PRIVATE_TOKEN=example"},
	}
	host := &container.HostConfig{}
	net := &network.NetworkingConfig{}
	created, err := cli.ContainerCreate(t.Context(), config, host, net, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cli.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true})
	})

	err = cli.ContainerStart(t.Context(), created.ID, container.StartOptions{})
	require.NoError(t, err)

	info, err := cli.ContainerInspect(t.Context(), created.ID)
	require.NoError(t, err)

	original := map[string][]byte{
		"vervonomicon.yaml": []byte("version: '1'\nservice:\n  name: app\n"),
		defaultDeploymentFile: []byte("app:\n  image: alpine:3\n  volumes:\n    - name: old\n      path: /old\n" +
			"env:\n  PREVIOUS:\n    value: preserved\nnetworks:\n  - type: vcn\n    name: remote\n"),
		"ingress.conf": []byte("preserve me"),
	}
	opts := OnboardOptions{ServiceName: "sample", Environment: "test", IsKeepingPorts: true}
	files, err := OnboardFiles(original, info, info, opts)
	require.NoError(t, err)
	require.Equal(t, []byte("preserve me"), files["ingress.conf"])

	descriptor, err := MergeEnvironment(files, "test")
	require.NoError(t, err)
	require.Equal(t, "preserved", *(*descriptor.Deployment.Env)["PREVIOUS"].Value)
	require.Equal(t, "container", *(*descriptor.Deployment.Env)["DIFF_TEST"].Value)
	require.Contains(t, descriptor.Deployment.Networks, verv.Network{Type: verv.NetworkTypeVcn, Name: "remote"})
	require.Contains(t, descriptor.Deployment.App.Volumes, verv.VolumeMount{Name: "old", Path: "/old"})
	require.Equal(t, "sleep 300", descriptor.Deployment.App.Command)
}

func TestOnboardRuntimeKeptHostSettingsWithRealDocker(t *testing.T) {
	t.Parallel()

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })

	test_helper.EnsurePulled(t, cli, onboardTestImage)

	name := "onboard-settings-" + uuid.NewString()[:8]
	config := &container.Config{Image: onboardTestImage, Cmd: []string{onboardTestCommand, "300"}}
	host := &container.HostConfig{
		Privileged: true, ReadonlyRootfs: true, CapAdd: []string{"NET_ADMIN"},
		Resources: container.Resources{Devices: []container.DeviceMapping{{
			PathOnHost: "/dev/null", PathInContainer: "/dev/null", CgroupPermissions: "rwm",
		}}},
	}
	net := &network.NetworkingConfig{}
	created, err := cli.ContainerCreate(t.Context(), config, host, net, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cli.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true})
	})

	info, err := cli.ContainerInspect(t.Context(), created.ID)
	require.NoError(t, err)

	opts := OnboardOptions{ServiceName: name}
	files, err := OnboardFiles(nil, info, info, opts)
	require.NoError(t, err)

	descriptor, err := MergeEnvironment(files, "")
	require.NoError(t, err)

	blocks := OnboardDiffBlocks(info, info, opts, descriptor)
	unsupported := map[string]bool{}

	for _, block := range blocks {
		if block.GetStatus() == pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE {
			unsupported[block.GetTitle()] = block.GetHint() == runtimeKeptHint
		}
	}

	require.True(t, unsupported["Privileged"])
	require.True(t, unsupported["Read-only root"])
	require.True(t, unsupported["Added capabilities"])
	require.True(t, unsupported["Devices"])
}

func TestOnboardRuntimeKeptNamespacesWithRealDocker(t *testing.T) {
	t.Parallel()

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })

	test_helper.EnsurePulled(t, cli, onboardTestImage)

	name := "onboard-namespaces-" + uuid.NewString()[:8]
	config := &container.Config{Image: onboardTestImage, Cmd: []string{onboardTestCommand, "300"}}
	host := &container.HostConfig{PidMode: hostNetworkName, IpcMode: hostNetworkName}
	net := &network.NetworkingConfig{}
	created, err := cli.ContainerCreate(t.Context(), config, host, net, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cli.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true})
	})

	info, err := cli.ContainerInspect(t.Context(), created.ID)
	require.NoError(t, err)

	blocks := OnboardDiffBlocks(info, info, OnboardOptions{}, verv.Descriptor{})
	paths := map[string]bool{}

	for _, block := range blocks {
		if block.GetStatus() == pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE &&
			block.GetHint() == runtimeKeptHint {
			paths[block.GetContainerJsonPath()] = true
		}
	}

	require.True(t, paths["HostConfig.PidMode"])
	require.True(t, paths["HostConfig.IpcMode"])
}
