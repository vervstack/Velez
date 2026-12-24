package settings

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.redsock.ru/toolbox"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func testDaemonConfigService(t *testing.T) (*SettingsServiceImpl, string, *bool) {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), "daemon.json")
	launched := false

	s := &SettingsServiceImpl{
		daemonCfg: &daemonConfigDeps{
			filePath:        filePath,
			apiPort:         "53890",
			selfContainerID: func() *string { return toolbox.ToPtr("self123") },
			isBlocked:       func(context.Context) (bool, error) { return false, nil },
			inspectOwn: func(context.Context, string) (container.InspectResponse, error) {
				return container.InspectResponse{}, nil
			},
			launch: func(context.Context, container.InspectResponse, string) error {
				launched = true

				return nil
			},
		},
	}

	return s, filePath, &launched
}

func TestDaemonConfig_GetMissingVsMounted(t *testing.T) {
	s, filePath, _ := testDaemonConfigService(t)

	got, err := s.GetDaemonConfig(context.Background())
	require.NoError(t, err)
	require.False(t, got.IsMounted)

	require.NoError(t, os.WriteFile(filePath, []byte(`{"log-driver":"json-file"}`), 0o644))

	got, err = s.GetDaemonConfig(context.Background())
	require.NoError(t, err)
	require.True(t, got.IsMounted)
	require.JSONEq(t, `{"log-driver":"json-file"}`, got.Content)
}

func TestDaemonConfig_SaveValidationAndInPlaceWrite(t *testing.T) {
	s, filePath, _ := testDaemonConfigService(t)

	_, err := s.SaveDaemonConfig(context.Background(), `{}`)
	require.ErrorIs(t, err, user_errors.ErrDaemonConfigNotMounted)

	require.NoError(t, os.WriteFile(filePath, []byte(`{"a":1}`), 0o644))

	beforeInfo, err := os.Stat(filePath)
	require.NoError(t, err)

	_, err = s.SaveDaemonConfig(context.Background(), `{not-json`)
	require.ErrorIs(t, err, user_errors.ErrDaemonConfigInvalidJSON)

	saved, err := s.SaveDaemonConfig(context.Background(), `{"registry-mirrors":["http://example:5000"]}`)
	require.NoError(t, err)
	require.Contains(t, saved, "\n")

	afterInfo, err := os.Stat(filePath)
	require.NoError(t, err)
	require.True(t, os.SameFile(beforeInfo, afterInfo), "single-file bind mount inode must stay the same")

	onDisk, err := os.ReadFile(filePath)
	require.NoError(t, err)
	require.Equal(t, saved, string(onDisk))
}

func TestDaemonConfig_SetupBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("already mounted is a no-op", func(t *testing.T) {
		s, filePath, launched := testDaemonConfigService(t)
		require.NoError(t, os.WriteFile(filePath, []byte(`{}`), 0o644))

		require.NoError(t, s.SetupDaemonConfig(ctx))
		require.False(t, *launched)
	})

	t.Run("requires running inside container", func(t *testing.T) {
		s, _, launched := testDaemonConfigService(t)

		s.daemonCfg.selfContainerID = func() *string { return nil }

		require.ErrorIs(t, s.SetupDaemonConfig(ctx), user_errors.ErrDaemonConfigRequiresContainer)
		require.False(t, *launched)
	})

	t.Run("rejects concurrent restart", func(t *testing.T) {
		s, _, launched := testDaemonConfigService(t)

		s.daemonCfg.isBlocked = func(context.Context) (bool, error) { return true, nil }

		require.ErrorIs(t, s.SetupDaemonConfig(ctx), user_errors.ErrDaemonConfigRestartInProgress)
		require.False(t, *launched)
	})

	t.Run("launches self-swap when unmounted", func(t *testing.T) {
		s, _, launched := testDaemonConfigService(t)

		require.NoError(t, s.SetupDaemonConfig(ctx))
		require.True(t, *launched)
	})
}
