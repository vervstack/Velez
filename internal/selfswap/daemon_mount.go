package selfswap

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"
)

const (
	DaemonConfigContainerPath = "/etc/docker/daemon.json"
	daemonConfigHostDir       = "/etc/docker"
	daemonConfigHostFile      = daemonConfigHostDir + "/daemon.json"
	supervisorHostEtcDocker   = "/host/etc/docker"
	supervisorHostDaemonJSON  = supervisorHostEtcDocker + "/daemon.json"

	daemonConfigFileMode    = 0o644
	EnvExtraBinds           = "VELEZ_SELF_UPGRADE_EXTRA_BINDS"
	EnvEnsureHostDaemonJSON = "VELEZ_SELF_UPGRADE_ENSURE_HOST_DAEMON_JSON"
)

// LaunchDaemonConfigMount restarts Velez on its current image with host
// /etc/docker/daemon.json bind-mounted to DaemonConfigContainerPath. The
// supervisor creates a missing host file (with {}) before any cutover so Docker
// never auto-creates a directory at the mount source.
func LaunchDaemonConfigMount(
	ctx context.Context, cli client.APIClient, own container.InspectResponse, apiPort string,
) error {
	extraBinds := []mount.Mount{{
		Type:   mount.TypeBind,
		Source: daemonConfigHostFile,
		Target: DaemonConfigContainerPath,
	}}

	err := launchAutoUpgrade(ctx, cli, own, own.Config.Image, apiPort, extraBinds, true)
	if err != nil {
		return rerrors.Wrap(err, "error launching daemon.json mount supervisor")
	}

	return nil
}

func appendExtraBinds(hostConfig *container.HostConfig, extra []mount.Mount) {
	if hostConfig == nil || len(extra) == 0 {
		return
	}

	existingTargets := make(map[string]struct{}, len(hostConfig.Binds)+len(hostConfig.Mounts))
	for _, bind := range hostConfig.Binds {
		_, rest, found := strings.Cut(bind, ":")
		if !found {
			continue
		}

		target, _, _ := strings.Cut(rest, ":")

		existingTargets[target] = struct{}{}
	}

	for _, m := range hostConfig.Mounts {
		existingTargets[m.Target] = struct{}{}
	}

	for _, m := range extra {
		if _, ok := existingTargets[m.Target]; ok {
			continue
		}

		hostConfig.Mounts = append(hostConfig.Mounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: m.Source,
			Target: m.Target,
		})
		existingTargets[m.Target] = struct{}{}
	}
}

func ensureHostDaemonJSONFile(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if info.IsDir() {
			return rerrors.New("host daemon.json path is a directory: " + path)
		}

		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return rerrors.Wrap(err, "error checking host daemon.json")
	}

	err = os.WriteFile(path, []byte("{}\n"), daemonConfigFileMode)
	if err != nil {
		return rerrors.Wrap(err, "error creating initial host daemon.json")
	}

	return nil
}
