// Package settings implements service.SettingsService - node-wide Velez
// settings.
package settings

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/clients/node_clients/runtime_policy"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	sysboxRuntimeName = "sysbox-runc"
)

type WorkerSettingsApplier interface {
	ApplySettings(ctx context.Context, isEnabled bool, periodSeconds int64) error
}

type SettingsServiceImpl struct {
	dataStorage storage.Storage
	docker      node_clients.Docker
	defaults    domain.Settings
	worker      WorkerSettingsApplier
	updateMu    sync.Mutex
	daemonCfg   *daemonConfigDeps
}

func New(
	dataStorage storage.Storage, docker node_clients.Docker, defaults domain.Settings, worker WorkerSettingsApplier,
) *SettingsServiceImpl {
	return &SettingsServiceImpl{
		dataStorage: dataStorage,
		docker:      docker,
		defaults:    defaults,
		worker:      worker,
	}
}

func (s *SettingsServiceImpl) GetSettings(ctx context.Context) (domain.Settings, error) {
	settings, err := s.dataStorage.Settings().GetSettings(ctx)
	if err != nil {
		return domain.Settings{}, rerrors.Wrap(err, "error getting settings")
	}

	return resolveSettings(settings, s.defaults), nil
}

func (s *SettingsServiceImpl) UpdateSettings(
	ctx context.Context, req domain.UpdateSettingsReq,
) (domain.Settings, error) {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	if req.SelfUpgradeTrack != nil && !validSelfUpgradeTrack(*req.SelfUpgradeTrack) {
		return domain.Settings{}, rerrors.Wrap(user_errors.ErrSelfUpgradeTrackInvalid)
	}

	if req.AutoUpdateCheckPeriodSeconds != nil {
		clamped := max(1, *req.AutoUpdateCheckPeriodSeconds)

		req.AutoUpdateCheckPeriodSeconds = &clamped
	}

	repository := s.dataStorage.Settings()

	stored, err := repository.GetSettings(ctx)
	if err != nil {
		return domain.Settings{}, rerrors.Wrap(err, "error getting settings")
	}

	current := resolveSettings(stored, s.defaults)
	updated := mergeSettings(current, req)

	if updated.IsSysboxEnabled && !current.IsSysboxEnabled {
		err = s.ensureSysboxRuntime(ctx)
		if err != nil {
			return domain.Settings{}, rerrors.Wrap(err)
		}
	}

	result, err := repository.UpdateSettings(ctx, req)
	if err != nil {
		return domain.Settings{}, rerrors.Wrap(err, "error updating settings")
	}

	resolved := resolveSettings(result, s.defaults)

	if current.IsAutoUpdateEnabled != resolved.IsAutoUpdateEnabled ||
		current.AutoUpdateCheckPeriodSeconds != resolved.AutoUpdateCheckPeriodSeconds {
		err = s.worker.ApplySettings(ctx, resolved.IsAutoUpdateEnabled, resolved.AutoUpdateCheckPeriodSeconds)
		if err != nil {
			return domain.Settings{}, rerrors.Wrap(err, "error applying auto-update worker settings")
		}
	}

	return resolved, nil
}

func (s *SettingsServiceImpl) ListWhitelistedImages(ctx context.Context) ([]domain.WhitelistedImageEntry, error) {
	stored, err := s.dataStorage.Whitelist().List(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing whitelisted images")
	}

	return buildWhitelistEntries(runtime_policy.BuiltinWhitelist(), stored), nil
}

func (s *SettingsServiceImpl) RemoveWhitelistedImage(ctx context.Context, id string) error {
	imageUuid, err := uuid.Parse(id)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrWhitelistedImageIdInvalid, id)
	}

	err = s.dataStorage.Whitelist().Remove(ctx, imageUuid)
	if err != nil {
		return rerrors.Wrap(err, "error removing whitelisted image")
	}

	return nil
}

func buildWhitelistEntries(
	builtin []string, stored []domain.WhitelistedImage,
) []domain.WhitelistedImageEntry {
	entries := make([]domain.WhitelistedImageEntry, 0, len(builtin)+len(stored))

	for _, repository := range builtin {
		entry := domain.WhitelistedImageEntry{
			Repository: repository,
			IsBuiltin:  true,
		}

		entries = append(entries, entry)
	}

	for _, image := range stored {
		entry := domain.WhitelistedImageEntry{
			Id:         image.Id.String(),
			Repository: image.Repository,
		}

		entries = append(entries, entry)
	}

	return entries
}

func (s *SettingsServiceImpl) ensureSysboxRuntime(ctx context.Context) error {
	isRegistered, err := dockerutils.HasRuntime(ctx, s.docker.Client(), sysboxRuntimeName)
	if err != nil {
		return rerrors.Wrap(err, "error checking sysbox runtime")
	}

	if !isRegistered {
		return rerrors.Wrap(user_errors.ErrSysboxRuntimeUnavailable)
	}

	return nil
}

func mergeSettings(current domain.Settings, req domain.UpdateSettingsReq) domain.Settings {
	if req.IsSysboxEnabled != nil {
		current.IsSysboxEnabled = *req.IsSysboxEnabled
	}

	if req.IsSysboxWhitelistIgnored != nil {
		current.IsSysboxWhitelistIgnored = *req.IsSysboxWhitelistIgnored
	}

	if req.IsAutoUpdateEnabled != nil {
		current.IsAutoUpdateEnabled = *req.IsAutoUpdateEnabled
	}

	if req.AutoUpdateCheckPeriodSeconds != nil {
		current.AutoUpdateCheckPeriodSeconds = *req.AutoUpdateCheckPeriodSeconds
	}

	if req.IsSelfUpgradeEnabled != nil {
		current.IsSelfUpgradeEnabled = *req.IsSelfUpgradeEnabled
	}

	if req.SelfUpgradeTrack != nil {
		current.SelfUpgradeTrack = *req.SelfUpgradeTrack
	}

	return current
}

func resolveSettings(stored domain.StoredSettings, defaults domain.Settings) domain.Settings {
	defaults.IsSysboxEnabled = stored.IsSysboxEnabled
	defaults.IsSysboxWhitelistIgnored = stored.IsSysboxWhitelistIgnored
	defaults.WhitelistedImages = stored.WhitelistedImages

	overrides := domain.UpdateSettingsReq{
		IsAutoUpdateEnabled:          stored.IsAutoUpdateEnabled,
		AutoUpdateCheckPeriodSeconds: stored.AutoUpdateCheckPeriodSeconds,
		IsSelfUpgradeEnabled:         stored.IsSelfUpgradeEnabled,
		SelfUpgradeTrack:             stored.SelfUpgradeTrack,
	}
	resolved := mergeSettings(defaults, overrides)

	resolved.AutoUpdateCheckPeriodSeconds = max(1, resolved.AutoUpdateCheckPeriodSeconds)

	return resolved
}

func validSelfUpgradeTrack(track domain.SelfUpgradeTrack) bool {
	switch track {
	case domain.SelfUpgradeTrackPatch, domain.SelfUpgradeTrackMinor,
		domain.SelfUpgradeTrackRc, domain.SelfUpgradeTrackMajor:
		return true
	default:
		return false
	}
}
