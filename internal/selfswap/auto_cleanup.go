package selfswap

import (
	"context"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
)

const (
	backupCleanupTimeout = 3 * time.Minute
)

// CleanupAutoUpgradeBackup runs at boot. The replacement can already be
// serving HTTP under its temporary name while the supervisor is promoting it.
func CleanupAutoUpgradeBackup(ctx context.Context, cli client.APIClient, selfId string) {
	ctx, cancel := context.WithTimeout(ctx, backupCleanupTimeout)
	defer cancel()

	self, err := cli.ContainerInspect(ctx, selfId)
	if err != nil || self.Config == nil {
		return
	}

	previousId := self.Config.Labels[autoPreviousIdLabel]
	originalName := self.Config.Labels[autoOriginalNameLabel]

	if previousId == "" || originalName == "" {
		return
	}

	err = waitForAutoBackupCleanup(ctx, cli, self.ID, previousId, originalName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("could not clean up previous Velez after self-upgrade")
	}
}

func waitForAutoBackupCleanup(
	ctx context.Context,
	cli client.APIClient,
	selfId, previousId, originalName string,
) error {
	ticker := time.NewTicker(probePeriod)
	defer ticker.Stop()

	for {
		isDone, err := cleanAutoBackup(ctx, cli, selfId, previousId, originalName)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if isDone {
			return nil
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(ctx.Err(), "error waiting for self-upgrade promotion")
		case <-ticker.C:
		}
	}
}

func cleanAutoBackup(ctx context.Context, cli client.APIClient, selfId, previousId, originalName string) (bool, error) {
	_, err := cli.ContainerInspect(ctx, autoSupervisorName)
	if err == nil {
		return false, nil
	}

	if !errdefs.IsNotFound(err) {
		return false, rerrors.Wrap(err, "error checking supervisor before backup cleanup")
	}

	self, err := cli.ContainerInspect(ctx, selfId)
	if err != nil {
		return false, rerrors.Wrap(err, "error checking replacement name before backup cleanup")
	}

	if containerName(self.Name) != originalName {
		return true, nil
	}

	backup, err := cli.ContainerInspect(ctx, autoBackupName)
	if errdefs.IsNotFound(err) {
		return true, nil
	}

	if err != nil {
		return false, rerrors.Wrap(err, "error inspecting self-upgrade backup")
	}

	if !isAutoBackup(previousId, backup) {
		return true, nil
	}

	options := container.RemoveOptions{}

	err = cli.ContainerRemove(ctx, previousId, options)
	if err != nil && !errdefs.IsNotFound(err) {
		return false, rerrors.Wrap(err, "error removing self-upgrade backup")
	}

	log.Ctx(ctx).Info().
		Str("container", autoBackupName).
		Str("id", previousId).
		Msg("removed previous Velez after self-upgrade")

	return true, nil
}

func isAutoBackup(previousId string, backup container.InspectResponse) bool {
	return backup.ID == previousId && containerName(backup.Name) == autoBackupName &&
		backup.State != nil && backup.State.Status == container.StateExited
}
