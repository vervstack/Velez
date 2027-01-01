package clickhouse

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	testAlpha      = "clickhouse_alpha"
	testTableIfNot = "CREATE TABLE IF NOT EXISTS `t` (id UInt64) ENGINE = Memory"
	db1            = "db1"
)

func Test_RenderConfig_StandaloneOneNode(t *testing.T) {
	t.Parallel()

	self := Member{
		KeeperId: 1, Shard: 1, Replica: testAlpha, Host: testAlpha,
		NativePort: 9000, InterserverPort: 9009, KeeperHost: testAlpha, KeeperPort: 9181,
		RaftHost: testAlpha, RaftPort: 9234,
	}

	data, err := RenderConfig(self, []Member{self}, "default", "s3cr&et<\"'>")
	require.NoError(t, err)

	var decoded configuration

	err = xml.Unmarshal(data, &decoded)
	require.NoError(t, err)
	require.True(t, decoded.Keeper.EnableReconfiguration)
	require.Len(t, decoded.Keeper.Servers, 1)
	require.NotEqual(t, "127.0.0.1", decoded.Keeper.Servers[0].Hostname)
	require.Equal(t, testAlpha, decoded.InterserverHost)
	require.Len(t, decoded.ZooKeeper, 1)
	require.Len(t, decoded.Shards, 1)
	require.Len(t, decoded.Shards[0].Replicas, 1)
	require.Equal(t, `s3cr&et<"'>`, decoded.Shards[0].Replicas[0].Password)
	require.Equal(t, "1", decoded.Macros.Shard)
	require.Equal(t, testAlpha, decoded.Macros.Replica)
	require.False(t, strings.Contains(string(data), "default_database_engine"))
}

func Test_RenderConfig_ThreeShardsSortedAndZooKeeperExcludesSelf(t *testing.T) {
	t.Parallel()

	members := []Member{
		{KeeperId: 3, Shard: 2, Replica: "clickhouse_c", Host: "c-host", NativePort: 19000, InterserverPort: 19009,
			KeeperHost: "c-host", KeeperPort: 19181, RaftHost: "c-ip", RaftPort: 19234},
		{KeeperId: 1, Shard: 1, Replica: "clickhouse_a", Host: "a-host", NativePort: 9000, InterserverPort: 9009,
			KeeperHost: "a-host", KeeperPort: 9181, RaftHost: "a-ip", RaftPort: 9234},
		{KeeperId: 2, Shard: 2, Replica: "clickhouse_b", Host: "b-host", NativePort: 9000, InterserverPort: 9009,
			KeeperHost: "b-host", KeeperPort: 9181, RaftHost: "b-ip", RaftPort: 9234},
	}
	self := members[0]

	data, err := RenderConfig(self, members, "admin", "pw")
	require.NoError(t, err)

	var decoded configuration

	err = xml.Unmarshal(data, &decoded)
	require.NoError(t, err)

	require.Equal(t, uint32(3), decoded.Keeper.Id)
	require.Len(t, decoded.Keeper.Servers, 3)
	require.Equal(t, uint32(1), decoded.Keeper.Servers[0].Id)
	require.Equal(t, uint32(3), decoded.Keeper.Servers[2].Id)

	require.Len(t, decoded.ZooKeeper, 3)
	require.Equal(t, loopbackHost, decoded.ZooKeeper[0].Host)

	for _, node := range decoded.ZooKeeper[1:] {
		require.NotEqual(t, "c-host", node.Host)
	}

	require.Len(t, decoded.Shards, 2)
	require.Equal(t, "a-host", decoded.Shards[0].Replicas[0].Host)
	require.Len(t, decoded.Shards[0].Replicas, 1)
	require.Len(t, decoded.Shards[1].Replicas, 2)
	require.Equal(t, "2", decoded.Macros.Shard)
	require.Equal(t, "clickhouse_c", decoded.Macros.Replica)
}

func Test_NormalizeReplicatedDatabaseDDL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		show     string
		contains string
	}{
		{
			name:     "plain three arg",
			show:     "CREATE DATABASE db1\nENGINE = Replicated('/clickhouse/databases/db1', '{shard}', '{replica}')",
			contains: "ENGINE = Replicated('/clickhouse/databases/db1', '{shard}', '{replica}')",
		},
		{
			name:     "already if not exists and backticks",
			show:     "CREATE DATABASE IF NOT EXISTS `db1` ENGINE = Replicated('/custom/db1', '{shard}', '{replica}')",
			contains: "CREATE DATABASE IF NOT EXISTS `db1`",
		},
		{
			name:     "custom path with quote and backslash",
			show:     `CREATE DATABASE db1 ENGINE = Replicated('/custom/it\'s\\x', 'z', 'r')`,
			contains: `ENGINE = Replicated('/custom/it\'s\\x', '{shard}', '{replica}')`,
		},
		{
			name:     "no replicated args falls back to default path",
			show:     "CREATE DATABASE db1 ENGINE = Atomic",
			contains: "ENGINE = Replicated('/clickhouse/databases/db1', '{shard}', '{replica}')",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := NormalizeReplicatedDatabaseDDL(db1, tc.show)
			require.NoError(t, err)
			require.Contains(t, got, tc.contains)
			require.Equal(t, 1, strings.Count(strings.ToUpper(got), "IF NOT EXISTS"))
		})
	}
}

func Test_AddIfNotExistsDDL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "table verbatim body preserved",
			in:   "CREATE TABLE `atomicdb`.`rt` (id UInt64) ENGINE = ReplicatedMergeTree('/zk/t', '{replica}') ORDER BY id",
			want: "CREATE TABLE IF NOT EXISTS `atomicdb`.`rt` (id UInt64) " +
				"ENGINE = ReplicatedMergeTree('/zk/t', '{replica}') ORDER BY id",
		},
		{
			name: "already if not exists unchanged count",
			in:   testTableIfNot,
			want: testTableIfNot,
		},
		{
			name: "or replace normalized",
			in:   "CREATE OR REPLACE TABLE `t` (id UInt64) ENGINE = Memory",
			want: testTableIfNot,
		},
		{
			name: "create database",
			in:   "CREATE DATABASE `adb` ENGINE = Atomic",
			want: "CREATE DATABASE IF NOT EXISTS `adb` ENGINE = Atomic",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := AddIfNotExistsDDL(tc.in)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}

	_, err := AddIfNotExistsDDL("DROP TABLE x")
	require.ErrorIs(t, err, user_errors.ErrClickhouseDDLUnsupported)

	_, err = NormalizeReplicatedDatabaseDDL("bad-name", "")
	require.Error(t, err)
}

func Test_CombineDatabaseRows(t *testing.T) {
	t.Parallel()

	dbs := []map[string]any{
		{"name": db1, "engine": "Replicated"},
		{"name": "default", "engine": "Atomic"},
	}
	counts := []map[string]any{{"database": db1, "table_count": "3"}}
	sizes := []map[string]any{{"database": db1, "size_bytes": "512"}}

	infos := CombineDatabaseRows(dbs, counts, sizes)
	require.Len(t, infos, 2)
	require.Equal(t, DatabaseInfo{Name: db1, Engine: "Replicated", TableCount: 3, SizeBytes: 512}, infos[0])
	require.Equal(t, uint64(0), infos[1].TableCount)
	require.True(t, domain.IsClickhouseListedDatabase(infos[0].Name, infos[0].TableCount))
	require.False(t, domain.IsClickhouseListedDatabase(infos[1].Name, infos[1].TableCount))
}

func Test_NormalizeClickhouseNameDoesNotMutateAndLabels(t *testing.T) {
	t.Parallel()

	raw := "clickhouse_my-group_1"
	copied := raw

	bare, full, err := domain.NormalizeClickhouseName(raw)
	require.NoError(t, err)
	require.Equal(t, copied, raw)
	require.Equal(t, "my-group_1", bare)
	require.Equal(t, "clickhouse_my-group_1", full)

	lbl := domain.ClickhouseLabels(full, "my-group_1", 2, 5, "", "10.0.0.9")
	require.Equal(t, "clickhouse_my-group_1", lbl[labels.VervServiceLabel])
	require.Equal(t, "my-group_1", lbl[labels.DisplayNameLabel])
	require.Equal(t, "clickhouse_my-group_1", lbl[labels.ClickhouseInstanceLabel])
	require.Equal(t, "my-group_1", lbl[labels.ClickhouseGroupLabel])
	require.Equal(t, "2", lbl[labels.ClickhouseShardLabel])
	require.Equal(t, "5", lbl[labels.ClickhouseKeeperIdLabel])
	require.Equal(t, "clickhouse_my-group_1", lbl[labels.ClickhouseReplicaLabel])
	require.Equal(t, "10.0.0.9", lbl[labels.ClickhouseReachableHostLabel])
}
