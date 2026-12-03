package jobs

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/stretchr/testify/require"
)

func Test_GarageDataPreserved_RequiresAllConfiguredMounts(t *testing.T) {
	t.Parallel()

	mounts := []container.MountPoint{
		{Type: mount.TypeVolume, Name: "garage-data", Destination: "/var/lib/garage"},
		{Type: mount.TypeTmpfs, Destination: "/var/lib/garage/volatile"},
		{Type: mount.TypeBind, Source: "/srv/garage", Destination: "/extra"},
	}

	multiDir := []byte(`data_dir = [{ path = "/var/lib/garage/data" }, { path = "/extra" }]`)

	require.True(t, garageDataPreserved(mounts, []byte(`data_dir = "/var/lib/garage/data"`)))
	require.True(t, garageDataPreserved(mounts, multiDir))
	require.False(t, garageDataPreserved(mounts, []byte(`data_dir = [{ path = "/extra" }, { path = "/unmounted" }]`)))
	require.False(t, garageDataPreserved(mounts, []byte(`data_dir = "/var/lib/garage/volatile/data"`)))
	require.False(t, garageDataPreserved(mounts, []byte(`data_dir = "/var/lib/garages"`)))
}
