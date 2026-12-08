package vervonomicon

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func TestBuildFromInspect(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		Config: &container.Config{
			Image: "registry.example/app:v2",
			Env:   []string{"TOKEN=secret=extra", "EMPTY=", "NO_VALUE"},
		},
		NetworkSettings: &container.NetworkSettings{},
	}

	info.NetworkSettings.Ports = nat.PortMap{
		"80/tcp":  []nat.PortBinding{{HostPort: "8080"}},
		"53/udp":  []nat.PortBinding{{HostPort: "5353"}},
		"443/tcp": nil,
	}

	files, err := BuildFromInspect("app", info)
	require.NoError(t, err)
	require.NotContains(t, string(files[defaultDeploymentFile]), "secret")

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Equal(t, "app", descriptor.Index.Service.Name)
	require.Equal(t, "registry.example/app:v2", descriptor.Deployment.App.Image)
	require.Equal(t, map[string]string{"TOKEN": "", "EMPTY": "", "NO_VALUE": ""}, descriptor.Deployment.App.Env)
	require.Equal(t, []verv.Port{
		{Port: 53, Protocol: verv.ProtocolUdp, ExposeTo: 5353},
		{Port: 80, Protocol: verv.ProtocolTcp, ExposeTo: 8080},
	}, descriptor.Deployment.App.Ports)
}

func TestBuildFromInspectMissingConfig(t *testing.T) {
	t.Parallel()

	_, err := BuildFromInspect("app", container.InspectResponse{})
	require.Error(t, err)
}
