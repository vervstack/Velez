package clickhouseaas

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_BuildCreateClickhousePayload_NormalizesWithoutMutatingCaller(t *testing.T) {
	t.Parallel()

	pub := true
	port := uint32(18123)
	emptyBox := ""
	callerPort := port

	req := &velez_api.CreateClickhouseInstance_Request{
		Name:            "clickhouse_mydb",
		Box:             &emptyBox,
		IsPortPublished: &pub,
		Port:            &port,
	}

	payload, err := buildCreateClickhousePayload(req)
	require.NoError(t, err)
	require.Equal(t, "mydb", payload.GetRequest().GetName())
	require.Equal(t, domain.ClickhouseAdminUserDefault, payload.GetRequest().GetAdminUsername())
	require.Equal(t, "clickhouse_mydb", req.GetName())
	require.Equal(t, callerPort, req.GetPort())
	require.Empty(t, req.GetAdminUsername())
}

func Test_BuildCreateClickhousePayload_RejectsBadInput(t *testing.T) {
	t.Parallel()

	_, err := buildCreateClickhousePayload(nil)
	require.ErrorIs(t, err, user_errors.ErrClickhouseRequestRequired)

	badBoxUser := "bad-user-name!"

	_, err = buildCreateClickhousePayload(&velez_api.CreateClickhouseInstance_Request{
		Name: "ok-name", AdminUsername: &badBoxUser,
	})
	require.Error(t, err)

	disabled := false
	hostPort := uint32(9000)

	_, err = buildCreateClickhousePayload(&velez_api.CreateClickhouseInstance_Request{
		Name: "ok-name", IsPortPublished: &disabled, Port: &hostPort,
	})
	require.Error(t, err)
}

func Test_BuildAddClickhousePayload_NeverCarriesPlaintextPassword(t *testing.T) {
	t.Parallel()

	role := "SHARD"
	pass := "super-secret-source-password"
	sourceURL := "http://10.1.2.3:8123"
	roleBad := "invalid-role"

	payload, err := buildAddClickhousePayload(&velez_api.AddClickhouseNode_Request{
		Name:                "clickhouse_replica2",
		Role:                &role,
		SourceHttpUrl:       &sourceURL,
		SourceAdminPassword: &pass,
	}, "replica2")
	require.NoError(t, err)
	require.Equal(t, "replica2", payload.GetRequest().GetName())
	require.Equal(t, domain.ClickhouseRoleShard, payload.GetRequest().GetRole())
	require.Empty(t, payload.GetRequest().GetSourceAdminPassword())
	require.Equal(t, "replica2", payload.GetPendingSecretOwner())
	require.Equal(t, "super-secret-source-password", pass)

	_, err = buildAddClickhousePayload(&velez_api.AddClickhouseNode_Request{
		Name: "replica3", Role: &roleBad, TargetName: strPtrLocal("root"),
	}, "")
	require.Error(t, err)

	badURL := "http://user:pw@10.1.2.3:8123"

	_, err = buildAddClickhousePayload(&velez_api.AddClickhouseNode_Request{
		Name: "replica3", SourceHttpUrl: &badURL,
	}, "")
	require.Error(t, err)
}

func Test_VpnIpv4FromListAndEndpoints(t *testing.T) {
	t.Parallel()

	nodes := []domain.VcnNode{{Name: "node-a", IpAddresses: []string{"fd00::1", "100.64.0.5"}}}
	require.Equal(t, "100.64.0.5", vpnIpv4FromList(nodes, "node-a"))
	require.Empty(t, vpnIpv4FromList(nodes, "missing"))

	summary := container.Summary{
		Labels: map[string]string{
			labels.VervServiceLabel:             "clickhouse_r1",
			labels.ClickhouseReachableHostLabel: "10.0.0.2",
		},
		Ports: []container.Port{{PrivatePort: 9000, PublicPort: 19000, Type: "tcp"}},
	}
	require.Equal(t, "10.0.0.2:19000", memberNativeEndpoint(summary))

	summaryNoExt := summary

	summaryNoExt.Labels = map[string]string{labels.VervServiceLabel: "clickhouse_r1"}
	require.Equal(t, "http://clickhouse_r1:8123", memberHttpEndpoint(summaryNoExt))
}

func strPtrLocal(s string) *string {
	return &s
}
