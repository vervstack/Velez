package container_runtime

import (
	"context"
	"fmt"
	"maps"
	"net"
	"strconv"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_DetachAdoptedContainer_PreservesLiveFilesystemAndPublishedPort(t *testing.T) {
	t.Parallel()

	const (
		originalLabel = "raw.label"
		configPath    = "/detach-test.toml"
		dataPath      = "/garage-data/data"
		fileMode      = 0o600
	)

	ctx := t.Context()
	api := test_helper.NewRealDockerAPI(t)
	runtime := newLabelRuntime(api, "", nil)
	name := test_helper.UniqueName(t, "detach-garage")
	volume := name + "-data"

	test_helper.EnsurePulled(t, api, test_helper.HelloWorldAppImage)

	port := nat.Port("8080/tcp")
	config := &container.Config{
		Image:        test_helper.HelloWorldAppImage,
		Labels:       map[string]string{originalLabel: "original-value"},
		ExposedPorts: nat.PortSet{port: {}},
	}

	hostConfig := &container.HostConfig{
		Binds:        []string{volume + ":/garage-data"},
		PortBindings: nat.PortMap{port: {{HostPort: freeDetachTestHostPort(t)}}},
	}

	created, err := api.ContainerCreate(ctx, config, hostConfig, nil, nil, name)
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		info, inspectErr := api.ContainerInspect(cleanupCtx, name)
		if inspectErr == nil {
			test_helper.RemoveContainer(t, api, info.ID)

			ref := info.Config.Labels[OnboardingSnapshotLabel]
			if ref != "" {
				_, _ = api.ImageRemove(cleanupCtx, ref, image.RemoveOptions{})
			}
		}

		_, _ = api.ImageRemove(cleanupCtx, detachedImageReference("/"+name), image.RemoveOptions{})
		_ = api.VolumeRemove(cleanupCtx, volume, true)
	})

	startOpts := container.StartOptions{}

	err = api.ContainerStart(ctx, created.ID, startOpts)
	require.NoError(t, err)

	raw, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.NotEmpty(t, raw.NetworkSettings.Ports[port])

	targetLabels := maps.Clone(raw.Config.Labels)

	targetLabels[labels.S3InstanceLabel] = "test-garage"
	targetLabels[labels.OnboardedFromLabel] = raw.ID

	extraEnv := []string{domain.S3OnboardedAdminTokenEnv + "=test-only"}

	err = runtime.AdoptContainer(ctx, raw, targetLabels, extraEnv, func(string) error { return nil })
	require.NoError(t, err)

	adopted, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.Equal(t, raw.NetworkSettings.Ports[port], adopted.NetworkSettings.Ports[port])

	err = runtime.CopyToContainer(ctx, adopted.ID, configPath, []byte("updated config"), fileMode)
	require.NoError(t, err)

	err = runtime.CopyToContainer(ctx, adopted.ID, dataPath, []byte("stored data"), fileMode)
	require.NoError(t, err)

	probeErr := context.Canceled

	err = runtime.DetachAdoptedContainer(ctx, adopted, func(string) error { return probeErr })
	require.ErrorIs(t, err, probeErr)

	restored, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.Equal(t, adopted.ID, restored.ID)
	require.True(t, restored.State.Running)

	err = runtime.DetachAdoptedContainer(ctx, restored, func(string) error { return nil })
	require.NoError(t, err)

	detached, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.True(t, detached.State.Running)
	require.Equal(t, raw.Config.Labels, detached.Config.Labels)
	require.Equal(t, raw.Config.Env, detached.Config.Env)
	require.Equal(t, raw.NetworkSettings.Ports[port], detached.NetworkSettings.Ports[port])

	content, err := runtime.CopyFromContainer(ctx, detached.ID, configPath)
	require.NoError(t, err)
	require.Equal(t, "updated config", string(content))

	content, err = runtime.CopyFromContainer(ctx, detached.ID, dataPath)
	require.NoError(t, err)
	require.Equal(t, "stored data", string(content))
}

// freeDetachTestHostPort picks a host port below Linux's ephemeral source-port range (32768+), which Docker's
// own empty-HostPort allocation scans first and then collides with host outbound sockets.
func freeDetachTestHostPort(t *testing.T) string {
	t.Helper()

	listenConfig := net.ListenConfig{}

	for candidate := 20000; candidate < 29000; candidate++ {
		listener, err := listenConfig.Listen(t.Context(), "tcp4", fmt.Sprintf(":%d", candidate))
		if err != nil {
			continue
		}

		_ = listener.Close()

		return strconv.Itoa(candidate)
	}

	t.Fatal("no free host port available in 20000-28999")

	return ""
}
