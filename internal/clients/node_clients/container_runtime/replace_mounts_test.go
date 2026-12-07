package container_runtime

import (
	"context"
	"slices"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/tests/test_helper"
)

// Mount replacement (e.g. ACME volume attach) must recreate the container
// from its ORIGINAL image - no commit/snapshot - and drop the backup once the
// replacement is up.
func Test_ReplaceContainerMounts_PreservesImageAndDropsBackup(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	api := test_helper.NewRealDockerAPI(t)
	runtime := newLabelRuntime(api, "", nil)
	name := test_helper.UniqueName(t, "replace-mounts")
	volume := name + "-data"
	extraVolume := name + "-acme"

	test_helper.EnsurePulled(t, api, test_helper.HelloWorldAppImage)

	port := nat.Port("8080/tcp")
	config := &container.Config{
		Image:        test_helper.HelloWorldAppImage,
		ExposedPorts: nat.PortSet{port: {}},
	}
	hostConfig := &container.HostConfig{
		Binds: []string{volume + ":/data"},
	}

	created, err := api.ContainerCreate(ctx, config, hostConfig, nil, nil, name)
	require.NoError(t, err)

	t.Cleanup(func() {
		cleanupCtx := context.Background()

		info, inspectErr := api.ContainerInspect(cleanupCtx, name)
		if inspectErr == nil {
			test_helper.RemoveContainer(t, api, info.ID)
		}

		_ = api.VolumeRemove(cleanupCtx, volume, true)
		_ = api.VolumeRemove(cleanupCtx, extraVolume, true)
	})

	err = api.ContainerStart(ctx, created.ID, container.StartOptions{})
	require.NoError(t, err)

	raw, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)

	extraMounts := []mount.Mount{
		{Type: mount.TypeVolume, Source: extraVolume, Target: "/etc/letsencrypt", ReadOnly: true},
	}

	err = runtime.ReplaceContainerMounts(ctx, raw, extraMounts)
	require.NoError(t, err)

	replaced, err := api.ContainerInspect(ctx, name)
	require.NoError(t, err)
	require.NotEqual(t, raw.ID, replaced.ID)
	require.True(t, replaced.State.Running)

	require.Equal(t, test_helper.HelloWorldAppImage, replaced.Config.Image,
		"mount replacement must recreate from the original image, not a committed snapshot")
	require.NotContains(t, replaced.Config.Labels, OnboardingSnapshotLabel)

	_, err = api.ContainerInspect(ctx, backupContainerName(raw.ID))
	require.Error(t, err, "backup container must be removed after successful mount replacement")

	require.Contains(t, replaced.HostConfig.Binds, volume+":/data")

	found := slices.ContainsFunc(replaced.Mounts, func(point container.MountPoint) bool {
		return point.Name == extraVolume && point.Destination == "/etc/letsencrypt" && !point.RW
	})
	require.True(t, found, "replacement must carry the extra mount, got %+v", replaced.Mounts)

	require.Equal(t, raw.NetworkSettings.Ports[port], replaced.NetworkSettings.Ports[port])
}
