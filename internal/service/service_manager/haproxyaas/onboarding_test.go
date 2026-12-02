package haproxyaas

import (
	"encoding/json"
	"testing"

	"github.com/sqlc-dev/pqtype"
	"github.com/stretchr/testify/require"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

func Test_CheckActiveBootstrapRequest_AutomaticDuplicate(t *testing.T) {
	t.Parallel()

	request := bootstrapRequestForTest(&velez_api.Port{Protocol: velez_api.Port_tcp})

	request.IsAsync = true

	active := &velez_api.BootstrapVcnSidecarTaskPayload{
		Request: bootstrapRequestForTest(&velez_api.Port{Protocol: velez_api.Port_tcp}),
		ResolvedPorts: []*velez_api.Port{{
			ServicePortNumber: 15432, ExposedTo: goproto.Uint32(15432), Protocol: velez_api.Port_tcp,
		}},
	}

	err := checkActiveBootstrapRequest(bootstrapTaskForTest(t, active), request)
	require.NoError(t, err)
	require.Nil(t, request.GetPorts()[0].ExposedTo)
	require.True(t, request.GetIsAsync())
}

func Test_CheckActiveBootstrapRequest_RejectsDifferentSettings(t *testing.T) {
	t.Parallel()

	automatic := bootstrapRequestForTest(&velez_api.Port{Protocol: velez_api.Port_tcp})
	explicit := bootstrapRequestForTest(&velez_api.Port{
		ServicePortNumber: 15432, ExposedTo: goproto.Uint32(15432), Protocol: velez_api.Port_tcp,
	})
	otherExplicit := bootstrapRequestForTest(&velez_api.Port{
		ServicePortNumber: 15433, ExposedTo: goproto.Uint32(15433), Protocol: velez_api.Port_tcp,
	})

	for _, testCase := range []struct {
		name     string
		active   *velez_api.BootstrapVcnSidecar_Request
		incoming *velez_api.BootstrapVcnSidecar_Request
	}{
		{name: "automatic versus explicit", active: explicit, incoming: automatic},
		{name: "different explicit port", active: explicit, incoming: otherExplicit},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			active := &velez_api.BootstrapVcnSidecarTaskPayload{Request: testCase.active}
			err := checkActiveBootstrapRequest(bootstrapTaskForTest(t, active), testCase.incoming)
			require.ErrorContains(t, err, "VCN bootstrap is already running with different settings")
		})
	}
}

func bootstrapRequestForTest(ports ...*velez_api.Port) *velez_api.BootstrapVcnSidecar_Request {
	return &velez_api.BootstrapVcnSidecar_Request{
		Name: "proxy", AuthKey: "key", LoginServerUrl: "https://headscale.example.com", Ports: ports,
	}
}

func bootstrapTaskForTest(t *testing.T, payload *velez_api.BootstrapVcnSidecarTaskPayload) tasks_queries.VelezTask {
	t.Helper()

	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	return tasks_queries.VelezTask{Context: pqtype.NullRawMessage{RawMessage: raw, Valid: true}}
}
