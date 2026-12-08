package container_runtime

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/stretchr/testify/require"
)

func Test_PrepareRecreate_RetargetsNetworkNamespace(t *testing.T) {
	t.Parallel()

	source := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			HostConfig: &container.HostConfig{NetworkMode: testBridgeDriver},
			State:      &container.State{Running: true},
		},
		Config: &container.Config{Hostname: "old-host"},
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{testBridgeDriver: {}},
		},
	}
	transform := func(_ *container.Config, host *container.HostConfig) {
		host.NetworkMode = "container:new-root"
	}

	spec := PrepareRecreate(source, transform, nil)

	require.Equal(t, container.NetworkMode("container:new-root"), spec.HostConfig.NetworkMode)
	require.Empty(t, spec.Config.Hostname)
	require.Nil(t, spec.Networking)
	require.Equal(t, container.NetworkMode(testBridgeDriver), source.HostConfig.NetworkMode)
}
