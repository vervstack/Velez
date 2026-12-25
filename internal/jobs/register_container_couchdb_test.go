package jobs

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/toolbox"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_CouchdbMissingEnv(t *testing.T) {
	login := couchdbLogin{Username: "admin", Password: "secret"}
	env := map[string]string{"COUCHDB_USER": "admin"}

	missing := couchdbMissingEnv(env, login)

	require.Equal(t, map[string]string{"COUCHDB_PASSWORD": "secret"}, missing)
	require.Equal(t, "admin", env["COUCHDB_USER"])
}

func Test_CouchdbRegister_ResolvesWizardBindMountLinksForRecreate(t *testing.T) {
	t.Parallel()

	const (
		dataSource = "/home/deployer/obsidian/couchdb-data"
		etcSource  = "/home/deployer/obsidian/couchdb-etc"
	)

	info := container.InspectResponse{
		Config:            &container.Config{},
		ContainerJSONBase: &container.ContainerJSONBase{HostConfig: &container.HostConfig{}},
		Mounts: []container.MountPoint{
			{Type: mount.TypeBind, Source: dataSource, Destination: "/opt/couchdb/data"},
			{Type: mount.TypeBind, Source: etcSource, Destination: "/opt/couchdb/etc/local.d"},
		},
	}

	payload := &velez_api.RegisterContainerTaskPayload{
		ServiceName: "couchdb_obsidian-couchdb",
		Pattern:     velez_api.ServicePattern_SERVICE_PATTERN_COUCHDB,
		BindMountLinks: []*velez_api.RegisterContainer_Request_BindMountLink{
			{Source: dataSource, IsKeptAsBind: true},
			{Source: etcSource, VolumeName: toolbox.ToPtr("obsidian_couchdb_etc")},
		},
	}

	_, err := resolveBindMountLinks(payload.GetServiceName(), info.Mounts, payload.GetBindMountLinks())
	require.NoError(t, err)

	upgrade := &velez_api.UpgradeSmerdTaskPayload{}

	err = applyRegisterOverrides(upgrade, info, payload)
	require.NoError(t, err)
	require.NotNil(t, upgrade.GetVolumesOverride())
	require.Len(t, upgrade.GetVolumesOverride().GetBindMounts(), 1)
	require.Equal(t, dataSource, upgrade.GetVolumesOverride().GetBindMounts()[0].GetSource())
	require.Equal(t, "/opt/couchdb/data", upgrade.GetVolumesOverride().GetBindMounts()[0].GetTarget())
	require.Contains(t, upgrade.GetVolumesOverride().GetVolumes(), &velez_api.Volume{
		VolumeName: "obsidian_couchdb_etc", ContainerPath: "/opt/couchdb/etc/local.d",
	})
}
