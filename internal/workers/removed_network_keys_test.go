package workers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func Test_removedNetworkKeys(t *testing.T) {
	t.Parallel()

	applied := []*velez_api.NetworkBind{
		{NetworkName: "b-net"},
		{NetworkName: "a-net"},
		{NetworkName: "shared-net"},
	}
	scheduled := []*velez_api.NetworkBind{
		{NetworkName: "shared-net"},
		{NetworkName: "new-net"},
	}

	require.Equal(t, []string{"a-net", "b-net"}, removedNetworkKeys(applied, scheduled))
	require.Empty(t, removedNetworkKeys(scheduled, scheduled))
}
