package clickhouse

import (
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRenderConfig(t *testing.T) {
	t.Parallel()

	const (
		firstName  = "first"
		secondName = "second"
	)

	first := Member{
		KeeperId: 1, Shard: 1, Replica: firstName, Host: firstName, NativePort: 9000,
		InterserverPort: 9009, KeeperHost: firstName, KeeperPort: 9181, RaftHost: firstName, RaftPort: 9234,
	}
	second := Member{
		KeeperId: 2, Shard: 2, Replica: secondName, Host: secondName, NativePort: 9000,
		InterserverPort: 9009, KeeperHost: secondName, KeeperPort: 9181, RaftHost: secondName, RaftPort: 9234,
	}
	members := []Member{second, first}
	original := append([]Member(nil), members...)
	data, err := RenderConfig(second, members, "admin", `p<&"'>`)
	require.NoError(t, err)
	require.Equal(t, original, members)

	var config configuration

	err = xml.Unmarshal(data, &config)
	require.NoError(t, err)
	require.True(t, config.Keeper.EnableReconfiguration)
	require.Equal(t, uint32(2), config.Keeper.Id)

	servers := []raftServer{{Id: 1, Hostname: firstName, Port: 9234}, {Id: 2, Hostname: secondName, Port: 9234}}
	require.Equal(t, servers, config.Keeper.Servers)
	require.Equal(t, []endpoint{{Host: loopbackHost, Port: 9181}, {Host: firstName, Port: 9181}}, config.ZooKeeper)
	require.Len(t, config.Shards, 2)
	require.Equal(t, `p<&"'>`, config.Shards[0].Replicas[0].Password)
	require.Equal(t, secondName, config.Shards[1].Replicas[0].Host)
	require.Equal(t, "2", config.Macros.Shard)
	require.NotContains(t, string(data), "default_database_engine")
}
