package jobs

import (
	"testing"

	"github.com/docker/docker/api/types/network"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_removeNetworkBinds(t *testing.T) {
	t.Parallel()

	binds := []*velez_api.NetworkBind{
		{NetworkName: oldNetTestName},
		{NetworkName: "new-net"},
		{NetworkName: "shared-net"},
	}

	got := removeNetworkBinds(binds, []string{oldNetTestName, "missing-net"})
	require.Equal(t, []*velez_api.NetworkBind{{NetworkName: "new-net"}, {NetworkName: "shared-net"}}, got)

	unchanged := removeNetworkBinds(binds, nil)
	require.Len(t, unchanged, 3)
}

const (
	oldNetTestName  = "old-test-net"
	keepNetTestName = "keep-test-net"
)

func Test_withoutNetworkEndpoints(t *testing.T) {
	t.Parallel()

	original := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			defaultBridgeNetwork: {},
			oldNetTestName:       {},
			keepNetTestName:      {},
		},
	}

	got := withoutNetworkEndpoints(original, []string{oldNetTestName})
	require.Len(t, got.EndpointsConfig, 2)
	require.NotContains(t, got.EndpointsConfig, oldNetTestName)
	require.Contains(t, got.EndpointsConfig, defaultBridgeNetwork)
	require.Contains(t, got.EndpointsConfig, keepNetTestName)
	require.Contains(t, original.EndpointsConfig, oldNetTestName)
}
