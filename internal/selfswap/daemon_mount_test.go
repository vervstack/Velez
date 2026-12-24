package selfswap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/stretchr/testify/require"
)

func TestAppendExtraBinds_AddsMissingAndSkipsExistingTargets(t *testing.T) {
	hostConfig := &container.HostConfig{
		Binds: []string{"/data:/data:ro"},
		Mounts: []mount.Mount{
			{Type: mount.TypeVolume, Source: "keys", Target: "/tmp/velez"},
		},
	}

	appendExtraBinds(hostConfig, []mount.Mount{
		{Type: mount.TypeBind, Source: "/other", Target: "/data"},
		{Type: mount.TypeBind, Source: "/other-keys", Target: "/tmp/velez"},
		{Type: mount.TypeBind, Source: daemonConfigHostFile, Target: DaemonConfigContainerPath},
		{Type: mount.TypeBind, Source: "/duplicate", Target: "/etc/docker/daemon.json"},
	})

	require.Len(t, hostConfig.Mounts, 2)
	require.Equal(t, "/etc/docker/daemon.json", hostConfig.Mounts[1].Target)
	require.Equal(t, mount.TypeBind, hostConfig.Mounts[1].Type)
}

func TestEnsureHostDaemonJSONFile(t *testing.T) {
	dir := t.TempDir()

	t.Run("creates missing file with valid json", func(t *testing.T) {
		path := filepath.Join(dir, "new.json")
		require.NoError(t, ensureHostDaemonJSONFile(path))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.JSONEq(t, "{}", string(content))
	})

	t.Run("keeps existing content untouched", func(t *testing.T) {
		path := filepath.Join(dir, "existing.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"hosts":["tcp://0.0.0.0:2375"]}`), 0o644))
		require.NoError(t, ensureHostDaemonJSONFile(path))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.JSONEq(t, `{"hosts":["tcp://0.0.0.0:2375"]}`, string(content))
	})

	t.Run("rejects directory path", func(t *testing.T) {
		dirPath := filepath.Join(dir, "as-dir")
		require.NoError(t, os.Mkdir(dirPath, 0o755))
		require.Error(t, ensureHostDaemonJSONFile(dirPath))
	})
}

func TestSettingsFromEnv_ExtraBindsAndDaemonFlag(t *testing.T) {
	t.Setenv(EnvTargetContainerId, "container123")
	t.Setenv(EnvExtraBinds, `[{"Type":"bind","Source":"/etc/docker/daemon.json","Target":"/etc/docker/daemon.json"}]`)
	t.Setenv(EnvEnsureHostDaemonJSON, "1")

	st, err := settingsFromEnv()
	require.NoError(t, err)
	require.True(t, st.ensureHostDaemonJSON)
	require.Len(t, st.extraBinds, 1)
	require.Equal(t, "/etc/docker/daemon.json", st.extraBinds[0].Source)
}
