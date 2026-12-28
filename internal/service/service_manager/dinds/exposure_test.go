package dinds

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
)

func Test_DindContainerPorts_Format(t *testing.T) {
	t.Parallel()

	ports := []container.Port{
		{IP: "0.0.0.0", PrivatePort: 80, PublicPort: 8080, Type: "tcp"},
		{PrivatePort: 81, Type: "tcp"},
	}
	require.Equal(t, "0.0.0.0:8080->80/tcp, 81/tcp", formatDindContainerPorts(ports))
}
func Test_DindPorts_Inspect(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{ContainerJSONBase: &container.ContainerJSONBase{
		HostConfig: &container.HostConfig{PortBindings: nat.PortMap{
			"80/tcp": []nat.PortBinding{{HostPort: "8080"}, {HostPort: "8080"}, {HostPort: ""}},
		}},
	}}
	require.Equal(t, []uint32{8080}, publishedHostPortsFromInspect(info))
}

func Test_DindSocketHostPortFromInspect(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{ContainerJSONBase: &container.ContainerJSONBase{
		HostConfig: &container.HostConfig{PortBindings: nat.PortMap{
			"2375/tcp": []nat.PortBinding{{HostPort: "49152"}},
		}},
	}}
	require.Equal(t, uint32(49152), socketHostPortFromInspect(info))
	require.Zero(t, socketHostPortFromInspect(container.InspectResponse{}))
}
