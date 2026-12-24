package selfswap

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
)

const (
	EnvAutoUpgradeSupervisor = "VELEZ_SELF_UPGRADE_SUPERVISOR"

	autoSupervisorName  = "velez-upgrade-supervisor"
	autoReplacementName = "velez_new"
	autoBackupName      = "velez_old"

	envAutoHealthUrl = "VELEZ_SELF_UPGRADE_HEALTH_URL"
	supervisorSocket = "/run/velez-upgrade/docker.sock"

	autoPreviousIdLabel   = "velez.self-upgrade.previous-id"
	autoOriginalNameLabel = "velez.self-upgrade.original-name"
)

var (
	//nolint:forbidigo // internal supervisor errors
	errAutoUpgradeSocket = rerrors.New("self-upgrade requires a local Docker socket")
	//nolint:forbidigo // internal supervisor errors
	errAutoUpgradeTarget = rerrors.New("self-upgrade requires a running, non-auto-remove Velez container")
)

func IsAutoUpgradeBlocked(ctx context.Context, cli client.APIClient) (bool, error) {
	for _, name := range []string{autoSupervisorName, autoReplacementName, autoBackupName, SwapperContainerName} {
		found, err := cli.ContainerInspect(ctx, name)
		if errdefs.IsNotFound(err) {
			continue
		}

		if err != nil {
			return false, rerrors.Wrap(err, "error checking self-upgrade containers")
		}

		if blocksAutoUpgrade(name, found) {
			return true, nil
		}
	}

	return false, nil
}

func blocksAutoUpgrade(name string, found container.InspectResponse) bool {
	if containerName(found.Name) != name {
		return false
	}

	// Manual redeploy retains exited swappers for their logs.
	if name == SwapperContainerName && found.State != nil {
		return !found.State.Dead && found.State.Status != container.StateExited
	}

	return true
}

// LaunchAutoUpgrade returns as soon as Docker starts the supervisor.
func LaunchAutoUpgrade(
	ctx context.Context, cli client.APIClient, old container.InspectResponse, targetImage string, apiPort string,
) error {
	return launchAutoUpgrade(ctx, cli, old, targetImage, apiPort, nil, false)
}

func launchAutoUpgrade(
	ctx context.Context,
	cli client.APIClient,
	old container.InspectResponse,
	targetImage string,
	apiPort string,
	extraBinds []mount.Mount,
	ensureHostDaemonJSON bool,
) error {
	err := validateAutoTarget(old)
	if err != nil {
		return rerrors.Wrap(err)
	}

	socket, err := autoUpgradeSocket(cli.DaemonHost(), old.Mounts)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = dockerutils.PullImage(ctx, cli, targetImage, true)
	if err != nil {
		return rerrors.Wrap(err, "error pulling supervisor image")
	}

	envs := []string{
		EnvAutoUpgradeSupervisor + "=1",
		EnvTargetContainerId + "=" + old.ID,
		EnvImage + "=" + targetImage,
		EnvHealthTimeout + "=" + strconv.FormatInt(int64(DefaultHealthTimeout/time.Second), 10),
		envAutoHealthUrl + "=" + localHealthUrl(apiPort),
	}

	supervisorMounts := []mount.Mount{
		{Type: mount.TypeBind, Source: socket, Target: supervisorSocket},
	}

	if len(extraBinds) > 0 {
		rawBinds, marshalErr := json.Marshal(extraBinds)
		if marshalErr != nil {
			return rerrors.Wrap(marshalErr, "error encoding extra binds")
		}

		envs = append(envs, EnvExtraBinds+"="+string(rawBinds))
	}

	if ensureHostDaemonJSON {
		envs = append(envs, EnvEnsureHostDaemonJSON+"=1")
		supervisorMounts = append(supervisorMounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: daemonConfigHostDir,
			Target: supervisorHostEtcDocker,
		})
	}

	config := &container.Config{
		Image: targetImage,
		// Older binaries reject this flag during config parsing before booting a node.
		Cmd: []string{"--self-upgrade-supervisor"},
		Env: envs,
	}

	hostConfig := &container.HostConfig{
		AutoRemove:  true,
		NetworkMode: "host",
		Mounts:      supervisorMounts,
	}

	// Docker enforces the name reservation atomically across worker ticks.
	created, err := cli.ContainerCreate(ctx, config, hostConfig, nil, nil, autoSupervisorName)
	if errdefs.IsConflict(err) {
		return nil
	}

	if err != nil {
		return rerrors.Wrap(err, "error creating self-upgrade supervisor")
	}

	startOptions := container.StartOptions{}

	err = cli.ContainerStart(ctx, created.ID, startOptions)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerOpTimeout)
		defer cancel()

		removeOptions := container.RemoveOptions{}

		removeErr := cli.ContainerRemove(cleanupCtx, created.ID, removeOptions)
		if removeErr != nil && !errdefs.IsNotFound(removeErr) && !errdefs.IsConflict(removeErr) {
			log.Ctx(ctx).Warn().Err(removeErr).Msg("could not remove unstarted self-upgrade supervisor")
		}

		return rerrors.Wrap(err, "error starting self-upgrade supervisor")
	}

	log.Ctx(ctx).Info().Str("image", targetImage).Msg("started self-upgrade supervisor")

	return nil
}

func validateAutoTarget(old container.InspectResponse) error {
	if old.ContainerJSONBase == nil || old.State == nil || !old.State.Running ||
		old.Config == nil || old.HostConfig == nil || old.HostConfig.AutoRemove {
		return rerrors.Wrap(errAutoUpgradeTarget)
	}

	return nil
}

func autoUpgradeSocket(daemonHost string, mounts []container.MountPoint) (string, error) {
	socket, isUnix := strings.CutPrefix(daemonHost, "unix://")
	if !isUnix || !filepath.IsAbs(socket) {
		return "", rerrors.Wrap(errAutoUpgradeSocket)
	}

	for _, entry := range mounts {
		if entry.Type == mount.TypeBind && entry.Destination == socket {
			return entry.Source, nil
		}
	}

	return socket, nil
}
