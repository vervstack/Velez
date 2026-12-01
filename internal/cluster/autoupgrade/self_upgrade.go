package autoupgrade

import (
	"context"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/selfswap"
)

const (
	selfUpgradeLaunchTimeout = 5 * time.Minute
)

type SettingsReader interface {
	GetSettings(ctx context.Context) (domain.Settings, error)
}

// ConfigureSelfUpgrade binds the settings service before the worker starts.
func (au *AutoUpgrade) ConfigureSelfUpgrade(settings SettingsReader, apiPort string) {
	au.selfUpgradeSettings = settings
	au.apiPort = apiPort
}

func (au *AutoUpgrade) checkSelfUpgrade(ctx context.Context, selfId *string) error {
	if selfId == nil || au.selfUpgradeSettings == nil || ctx.Err() != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, selfUpgradeLaunchTimeout)
	defer cancel()

	settings, err := au.selfUpgradeSettings.GetSettings(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error reading self-upgrade settings")
	}

	if !settings.IsSelfUpgradeEnabled {
		return nil
	}

	isBlocked, err := selfswap.IsAutoUpgradeBlocked(ctx, au.dockerAPI)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if isBlocked {
		return nil
	}

	own, err := au.dockerAPI.ContainerInspect(ctx, *selfId)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting own container for self-upgrade")
	}

	image := splitImage(own.Config.Image)

	_, isVersioned := parseSelfUpgradeTag(image.Tag)
	if !isVersioned {
		return nil
	}

	tags, err := listImageTags(ctx, image.Repo)
	if err != nil {
		return rerrors.Wrap(err)
	}

	tag, isNewer := pickSelfUpgradeTag(image.Tag, tags, settings.SelfUpgradeTrack)
	if !isNewer {
		return nil
	}

	err = selfswap.LaunchAutoUpgrade(ctx, au.dockerAPI, own, image.Repo+":"+tag, au.apiPort)
	if err != nil {
		return rerrors.Wrap(err, "error launching self-upgrade supervisor")
	}

	return nil
}
