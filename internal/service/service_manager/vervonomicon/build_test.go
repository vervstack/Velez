package vervonomicon

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

const (
	testAppImage      = "registry.example/app:v2"
	testDockerNetwork = "verv"
	testVcnNetwork    = "closed"
	testApiAlias      = "api"
)

func TestBuildFromInspect(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		Config: &container.Config{
			Image: testAppImage,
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
	require.Equal(t, testAppImage, descriptor.Deployment.App.Image)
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

func TestBuildFromInspectNetworks(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{Name: "/myapp", ID: "abcdef1234567890"},
		Config:            &container.Config{Image: testAppImage},
	}

	info.NetworkSettings = &container.NetworkSettings{}
	info.NetworkSettings.Networks = map[string]*network.EndpointSettings{
		defaultBridgeNetworkName: {Aliases: []string{"myapp"}},
		"host":                   nil,
		testDockerNetwork: {
			Aliases: []string{"myapp", "abcdef123456", testApiAlias},
		},
		"znet": {},
	}

	files, err := BuildFromInspect("myapp", info)
	require.NoError(t, err)

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.Equal(t, []verv.Network{
		{Type: verv.NetworkTypeDocker, Name: testDockerNetwork, Aliases: []string{testApiAlias}},
		{Type: verv.NetworkTypeDocker, Name: "znet"},
	}, descriptor.Deployment.Networks)
}

func TestBuildFromInspectNoUserNetworksWritesEmptyList(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{Config: &container.Config{Image: testAppImage}}

	info.NetworkSettings = &container.NetworkSettings{}
	info.NetworkSettings.Networks = map[string]*network.EndpointSettings{defaultBridgeNetworkName: {}}

	files, err := BuildFromInspect("app", info)
	require.NoError(t, err)
	require.Contains(t, string(files[defaultDeploymentFile]), "networks: []")

	descriptor, err := Parse(files)
	require.NoError(t, err)
	require.NotNil(t, descriptor.Deployment.Networks)
	require.Empty(t, descriptor.Deployment.Networks)
}
