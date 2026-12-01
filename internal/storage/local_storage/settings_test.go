package local_storage

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.redsock.ru/toolbox"

	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
)

func Test_LocalSettings_SurviveRestart(t *testing.T) {
	t.Parallel()

	var cfg config.Config

	cfg.Environment.LocalStatePath = filepath.Join(t.TempDir(), "local_state.json")

	manager := local_state.NewSecurityManager(cfg)
	require.NoError(t, manager.Start())

	repository := newSettingsStorage(manager)
	initial, err := repository.GetSettings(t.Context())
	require.NoError(t, err)
	require.Nil(t, initial.IsAutoUpdateEnabled)
	require.Nil(t, initial.AutoUpdateCheckPeriodSeconds)
	require.Nil(t, initial.IsSelfUpgradeEnabled)
	require.Nil(t, initial.SelfUpgradeTrack)

	req := domain.UpdateSettingsReq{
		IsAutoUpdateEnabled:          toolbox.ToPtr(false),
		AutoUpdateCheckPeriodSeconds: toolbox.ToPtr(int64(45)),
		IsSelfUpgradeEnabled:         toolbox.ToPtr(true),
		SelfUpgradeTrack:             toolbox.ToPtr(domain.SelfUpgradeTrackPatch),
	}
	expected, err := repository.UpdateSettings(t.Context(), req)
	require.NoError(t, err)

	*req.AutoUpdateCheckPeriodSeconds = 20

	restarted := local_state.NewSecurityManager(cfg)
	require.NoError(t, restarted.Start())

	repository = newSettingsStorage(restarted)

	persisted, err := repository.GetSettings(t.Context())
	require.NoError(t, err)
	require.Equal(t, expected, persisted)
	require.EqualValues(t, 45, *persisted.AutoUpdateCheckPeriodSeconds)
}
