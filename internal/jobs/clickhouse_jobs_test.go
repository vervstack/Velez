package jobs

import (
	"encoding/json"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func Test_ClickhouseTaskPayloads_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	bare := "myinst"
	env := environments.DefaultEnvironmentName
	create := &velez_api.CreateClickhouseInstanceTaskPayload{
		Request:           &velez_api.CreateClickhouseInstance_Request{Name: "myinst", Environment: &env},
		PortReservationId: "res-1",
	}

	var createOut velez_api.CreateClickhouseInstanceTaskPayload

	roundTripClickhouseJSON(t, create, &createOut)
	require.Equal(t, "myinst", createOut.GetRequest().GetName())
	require.Equal(t, "res-1", createOut.GetPortReservationId())

	role := domain.ClickhouseRoleReplica
	add := &velez_api.AddClickhouseNodeTaskPayload{
		Request:            &velez_api.AddClickhouseNode_Request{Name: bare, Role: &role},
		Group:              "ch-grp-alpha",
		Shard:              2,
		KeeperServerId:     4,
		Environment:        "PROD",
		PendingSecretOwner: "newbare",
	}

	var addOut velez_api.AddClickhouseNodeTaskPayload

	roundTripClickhouseJSON(t, add, &addOut)
	require.Equal(t, uint32(4), addOut.GetKeeperServerId())
	require.Equal(t, domain.ClickhouseRoleReplica, addOut.GetRequest().GetRole())
	require.Equal(t, "newbare", addOut.GetPendingSecretOwner())
}

func roundTripClickhouseJSON(t *testing.T, in, out any) {
	t.Helper()

	raw, err := json.Marshal(in)
	require.NoError(t, err)

	err = json.Unmarshal(raw, out)
	require.NoError(t, err)
}

func Test_MergeClickhouseMembersAndShardComputation(t *testing.T) {
	t.Parallel()

	m1 := clickhouse.Member{KeeperId: 1, Shard: 1, Replica: "clickhouse_a", Host: "a"}
	m2 := clickhouse.Member{KeeperId: 2, Shard: 1, Replica: "clickhouse_b", Host: "b-new"}
	updated := clickhouse.Member{KeeperId: 2, Shard: 1, Replica: "clickhouse_b", Host: "b-updated"}

	merged := mergeClickhouseMembers([]clickhouse.Member{m1, m2}, updated)
	require.Len(t, merged, 2)
	require.Equal(t, "b-updated", merged[1].Host)
	require.Equal(t, "b-new", m2.Host)

	summaries := []container.Summary{
		{Labels: map[string]string{
			labels.VervServiceLabel:        "clickhouse_root",
			labels.ClickhouseShardLabel:    "1",
			labels.ClickhouseKeeperIdLabel: "1",
		}},
		{Labels: map[string]string{
			labels.VervServiceLabel:        "clickhouse_r2",
			labels.ClickhouseShardLabel:    "3",
			labels.ClickhouseKeeperIdLabel: "7",
		}},
	}

	require.Equal(t, uint32(7), maxClickhouseKeeperId(summaries))
	require.Equal(t, uint32(4), computeAddClickhouseShard(domain.ClickhouseRoleShard, "", summaries))
	require.Equal(t, uint32(1), computeAddClickhouseShard(domain.ClickhouseRoleReplica, "clickhouse_root", summaries))

	labelsMap := domain.ClickhouseLabels("clickhouse_x", "grp", 2, 3, "clickhouse_x", "")
	require.True(t, domain.IsClickhouseContainer(labelsMap, "clickhouse_x"))
}
