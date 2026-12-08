package node_clients

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/stretchr/testify/require"
)

func TestStateDirHasVolume(t *testing.T) {
	t.Parallel()

	const (
		stateDir  = "/tmp/velez"
		parentDir = "/tmp"
	)

	tests := []struct {
		name        string
		stateDir    string
		mountType   mount.Type
		destination string
		want        bool
	}{
		{"bind exact", stateDir, mount.TypeBind, stateDir, true},
		{"bind parent", stateDir, mount.TypeBind, parentDir, true},
		{"named volume", stateDir, mount.TypeVolume, stateDir, true},
		{"no mount", stateDir, "", "", false},
		{"child mount", stateDir, mount.TypeBind, "/tmp/velez/child", false},
		{"prefix sibling", "/tmp/velez-other", mount.TypeBind, stateDir, false},
		{"non-volume", stateDir, mount.TypeTmpfs, stateDir, false},
		{"relative state dir", "tmp/velez", mount.TypeBind, parentDir, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mounts := []container.MountPoint{{Type: tc.mountType, Destination: tc.destination}}
			require.Equal(t, tc.want, stateDirHasVolume(tc.stateDir, mounts))
		})
	}
}

func TestStateDirHasVolumeOverlaidByTmpfs(t *testing.T) {
	t.Parallel()

	mounts := []container.MountPoint{
		{Type: mount.TypeBind, Destination: "/tmp"},
		{Type: mount.TypeTmpfs, Destination: "/tmp/velez"},
	}

	require.False(t, stateDirHasVolume("/tmp/velez", mounts))
}
