package couchdbaas

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/domain"
)

func TestCouchdbVpnIpv4(t *testing.T) {
	nodes := []domain.VcnNode{
		{Name: "other", IpAddresses: []string{"100.64.0.2"}},
		{Name: "couchdb-test-ts-sidecar", IpAddresses: []string{"fd00::1", "invalid", "100.64.0.3", "100.64.0.4"}},
		{Name: "ipv6-only", IpAddresses: []string{"fd00::2"}},
	}
	require.Equal(t, "100.64.0.3", couchdbVpnIpv4(nodes, "couchdb-test-ts-sidecar"))
	require.Empty(t, couchdbVpnIpv4(nodes, "missing"))
	require.Empty(t, couchdbVpnIpv4(nodes, "ipv6-only"))
}
