package settings

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/toolbox"

	"go.vervstack.ru/Velez/internal/domain"
)

func Test_PgSettings_NullableRoundTrip(t *testing.T) {
	dsn := os.Getenv("VELEZ_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a fresh migrated test database")
	}

	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	repository := NewPg(db)
	initial, err := repository.GetSettings(t.Context())
	require.NoError(t, err)
	require.Nil(t, initial.IsAutoUpdateEnabled)
	require.Nil(t, initial.AutoUpdateCheckPeriodSeconds)
	require.Nil(t, initial.IsSelfUpgradeEnabled)
	require.Nil(t, initial.SelfUpgradeTrack)

	legacyUpdate := domain.UpdateSettingsReq{IsSysboxWhitelistIgnored: toolbox.ToPtr(true)}
	legacy, err := repository.UpdateSettings(t.Context(), legacyUpdate)
	require.NoError(t, err)
	require.True(t, legacy.IsSysboxWhitelistIgnored)
	require.Nil(t, legacy.IsAutoUpdateEnabled)
	require.Nil(t, legacy.SelfUpgradeTrack)

	update := domain.UpdateSettingsReq{
		IsAutoUpdateEnabled:          toolbox.ToPtr(false),
		AutoUpdateCheckPeriodSeconds: toolbox.ToPtr(int64(45)),
		IsSelfUpgradeEnabled:         toolbox.ToPtr(true),
		SelfUpgradeTrack:             toolbox.ToPtr(domain.SelfUpgradeTrackPatch),
	}
	expected, err := repository.UpdateSettings(t.Context(), update)
	require.NoError(t, err)
	require.True(t, expected.IsSysboxWhitelistIgnored)

	unchanged := domain.UpdateSettingsReq{}
	actual, err := repository.UpdateSettings(t.Context(), unchanged)
	require.NoError(t, err)
	require.Equal(t, expected, actual)

	reloaded, err := NewPg(db).GetSettings(t.Context())
	require.NoError(t, err)

	reloaded.WhitelistedImages = nil
	require.Equal(t, expected, reloaded)
	require.Equal(t, update.IsAutoUpdateEnabled, reloaded.IsAutoUpdateEnabled)
	require.Equal(t, update.AutoUpdateCheckPeriodSeconds, reloaded.AutoUpdateCheckPeriodSeconds)
	require.Equal(t, update.IsSelfUpgradeEnabled, reloaded.IsSelfUpgradeEnabled)
	require.Equal(t, update.SelfUpgradeTrack, reloaded.SelfUpgradeTrack)
}
