package node_clients

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/rs/zerolog/log"
	"go.vervstack.ru/Velez/internal/cluster/env/containerinfo"
)

func checkStateMount(ctx context.Context, cli client.APIClient, statePath string) {
	containerId := containerinfo.GetContainerId()
	if containerId == nil {
		return
	}

	inspect, err := cli.ContainerInspect(ctx, *containerId)
	if err != nil {
		log.Warn().Err(err).Msg("could not check local state directory mount")

		return
	}

	stateDir, err := filepath.Abs(filepath.Dir(statePath))
	if err != nil {
		log.Warn().Err(err).Msg("could not resolve local state directory")

		return
	}

	if !stateDirHasVolume(stateDir, inspect.Mounts) {
		log.Warn().Str("path", stateDir).
			Msg("local state directory is not mounted; state will be lost if the container is recreated; " +
				"add -v <host-dir>:<dir> to the velez container (standard installs mount ~/velez:/tmp/velez)")
	}
}

func stateDirHasVolume(stateDir string, mounts []container.MountPoint) bool {
	if !filepath.IsAbs(stateDir) {
		return false
	}

	longest := -1
	isVolume := false

	for _, entry := range mounts {
		if !filepath.IsAbs(entry.Destination) {
			continue
		}

		relative, err := filepath.Rel(entry.Destination, stateDir)
		destination := filepath.Clean(entry.Destination)

		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
			len(destination) > longest {
			longest = len(destination)
			isVolume = entry.Type == mount.TypeBind || entry.Type == mount.TypeVolume
		}
	}

	return isVolume
}
