package vcn_api_impl

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
)

func TestNetworkUsersResponse(t *testing.T) {
	users := []domain.VcnNamespace{{Id: "1", Name: "alice"}, {Id: "2", Name: "bob"}, {Id: "3", Name: "empty"}}
	nodes := []domain.VcnNode{
		{Id: "a", Name: "laptop", UserId: "1", IsOnline: true, IpAddresses: []string{"100.64.0.1"}},
		{Id: "b", Name: "phone", UserId: "1"},
		{Id: "c", Name: "server", UserId: "2"},
		{Id: "d", UserId: ""},
		{Id: "e", UserId: "unknown"},
	}

	resp := networkUsersResponse(users, nodes)
	require.Len(t, resp.GetUsers(), 3)
	require.Len(t, resp.GetDetailedUsers(), 3)
	require.Equal(t, resp.GetUsers()[0], resp.GetDetailedUsers()[0].GetUser())
	require.Equal(t, resp.GetUsers()[1], resp.GetDetailedUsers()[1].GetUser())
	require.Len(t, resp.GetDetailedUsers()[0].GetNodes(), 2)
	require.Equal(t, "a", resp.GetDetailedUsers()[0].GetNodes()[0].GetId())
	require.Equal(t, "laptop", resp.GetDetailedUsers()[0].GetNodes()[0].GetHost())
	require.Equal(t, "online", resp.GetDetailedUsers()[0].GetNodes()[0].GetStatus())
	require.Equal(t, []string{"100.64.0.1"}, resp.GetDetailedUsers()[0].GetNodes()[0].GetIpAddresses())
	require.Equal(t, "offline", resp.GetDetailedUsers()[0].GetNodes()[1].GetStatus())
	require.Len(t, resp.GetDetailedUsers()[1].GetNodes(), 1)
	require.Equal(t, "c", resp.GetDetailedUsers()[1].GetNodes()[0].GetId())
	require.Empty(t, resp.GetDetailedUsers()[2].GetNodes())
}
