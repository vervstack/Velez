package vervonomicon

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func TestNetworkGroup(t *testing.T) {
	t.Parallel()

	app := container.Summary{ID: "app-id", Names: []string{"/app"}}
	host := container.Summary{ID: "host-id", Names: []string{"/host"}}
	member := container.Summary{ID: "member-id", Names: []string{"/member"}}
	other := container.Summary{ID: "other-id", Names: []string{"/other"}}

	app.HostConfig.NetworkMode = "container:host-id"
	member.HostConfig.NetworkMode = "container:app-id"

	owner, group, err := NetworkGroup([]container.Summary{app, host, member, other}, app.ID)
	require.NoError(t, err)
	require.Equal(t, host.ID, owner.ID)
	require.Equal(t, []container.Summary{host, member}, group)
}

func TestSidecarGroupRoundTrip(t *testing.T) {
	t.Parallel()

	app := container.InspectResponse{Config: &container.Config{Image: "app:1"}}
	files, err := BuildFromInspect("app", app)
	require.NoError(t, err)

	members := []container.InspectResponse{
		{
			ContainerJSONBase: &container.ContainerJSONBase{Name: "/app-ts-sidecar"},
			Config: &container.Config{Image: "tailscale/tailscale:1", Env: []string{
				"TS_HOSTNAME=app", "TS_EXTRA_ARGS=--login-server=https://vpn.example", "TS_AUTHKEY=secret",
			}},
		},
		{
			ContainerJSONBase: &container.ContainerJSONBase{Name: "/other"},
			Config:            &container.Config{Image: "other:1", Env: []string{"TOKEN=secret", "MODE=good"}},
		},
	}

	files, err = WithSidecarGroup(files, "app-ts-sidecar", members, map[string]string{"TOKEN": "secret"})
	require.NoError(t, err)
	require.NotContains(t, string(files[defaultDeploymentFile]), "secret")

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Equal(t, "app-ts-sidecar", descriptor.Deployment.NetworkHost)
	require.NotNil(t, descriptor.Deployment.Sidecars)
	require.Len(t, *descriptor.Deployment.Sidecars, 2)

	sidecars := *descriptor.Deployment.Sidecars
	require.Equal(t, verv.SidecarRoleHost, sidecars[0].Role)
	require.Equal(t, "app", sidecars[0].Vcn.Hostname)
	require.Equal(t, "https://vpn.example", sidecars[0].Vcn.LoginServer)
	require.Equal(t, verv.SidecarRoleMember, sidecars[1].Role)
	require.Equal(t, "TOKEN", *sidecars[1].Env["TOKEN"].VervVariable)
	require.Equal(t, "good", *sidecars[1].Env["MODE"].Value)
}
