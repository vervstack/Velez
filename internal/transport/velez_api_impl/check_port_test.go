package velez_api_impl

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
)

func TestCheckPortAvailabilityOutsidePool(t *testing.T) {
	t.Parallel()

	manager := ports.NewPortManager([]int{18001}, nil)
	impl := &Impl{portManager: manager}
	req := &velez_api.CheckPortAvailability_Request{Port: 18002}
	result, err := impl.CheckPortAvailability(context.Background(), req)
	require.NoError(t, err)
	require.False(t, result.GetAvailable())
	require.Equal(t, "outside this node's allowed pool", result.GetReason())
}

func TestCheckPortAvailabilityOwned(t *testing.T) {
	t.Parallel()

	manager := ports.NewPortManager([]int{18001}, []uint32{18001})
	impl := &Impl{portManager: manager}
	req := &velez_api.CheckPortAvailability_Request{Port: 18001}
	result, err := impl.CheckPortAvailability(context.Background(), req)
	require.NoError(t, err)
	require.False(t, result.GetAvailable())
	require.Equal(t, "already occupied", result.GetReason())
}
