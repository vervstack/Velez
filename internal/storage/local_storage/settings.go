package local_storage

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/domain"
)

type localSettings struct {
	state node_clients.StateManager
}

func newSettingsStorage(state node_clients.StateManager) *localSettings {
	return &localSettings{state: state}
}

func (l *localSettings) GetSettings(_ context.Context) (domain.StoredSettings, error) {
	return storedSettings(l.state.Get().Settings), nil
}

func (l *localSettings) UpdateSettings(_ context.Context, req domain.UpdateSettingsReq) (domain.StoredSettings, error) {
	state := l.state.GetForUpdate()
	current := &state.Settings

	if req.IsSysboxEnabled != nil {
		current.IsSysboxEnabled = *req.IsSysboxEnabled
	}

	if req.IsSysboxWhitelistIgnored != nil {
		current.IsSysboxWhitelistIgnored = *req.IsSysboxWhitelistIgnored
	}

	if req.IsAutoUpdateEnabled != nil {
		current.IsAutoUpdateEnabled = copySetting(req.IsAutoUpdateEnabled)
	}

	if req.AutoUpdateCheckPeriodSeconds != nil {
		current.AutoUpdateCheckPeriodSeconds = copySetting(req.AutoUpdateCheckPeriodSeconds)
	}

	if req.IsSelfUpgradeEnabled != nil {
		current.IsSelfUpgradeEnabled = copySetting(req.IsSelfUpgradeEnabled)
	}

	if req.SelfUpgradeTrack != nil {
		current.SelfUpgradeTrack = copySetting(req.SelfUpgradeTrack)
	}

	err := l.state.SaveAndRelease(state)
	if err != nil {
		return domain.StoredSettings{}, rerrors.Wrap(err, "error persisting node settings")
	}

	return storedSettings(state.Settings), nil
}

func storedSettings(current local_state.Settings) domain.StoredSettings {
	return domain.StoredSettings{
		IsSysboxEnabled:              current.IsSysboxEnabled,
		IsSysboxWhitelistIgnored:     current.IsSysboxWhitelistIgnored,
		IsAutoUpdateEnabled:          copySetting(current.IsAutoUpdateEnabled),
		AutoUpdateCheckPeriodSeconds: copySetting(current.AutoUpdateCheckPeriodSeconds),
		IsSelfUpgradeEnabled:         copySetting(current.IsSelfUpgradeEnabled),
		SelfUpgradeTrack:             copySetting(current.SelfUpgradeTrack),
	}
}

func copySetting[T bool | int64 | domain.SelfUpgradeTrack](value *T) *T {
	if value == nil {
		return nil
	}

	copied := *value

	return &copied
}
