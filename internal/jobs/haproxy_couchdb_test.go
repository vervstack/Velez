package jobs

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_renderCouchdbHaproxyConfig_ActiveBackupAndSwitchKeepsBackends(t *testing.T) {
	t.Parallel()

	meta := couchdbBackendsMeta{
		Active: "sc",
		Backends: []couchdbBackendMeta{
			{Name: "sc", Address: "100.64.0.1:5984", Role: int32(velez_api.CouchdbBackend_PRIMARY)},
			{Name: "rf", Address: "rf.internal:5984", Role: int32(velez_api.CouchdbBackend_BACKUP)},
		},
	}

	config, err := renderCouchdbHaproxyConfig(domain.HaproxyDefaultCouchdbPort, meta)
	require.NoError(t, err)

	expectedInitial := `defaults
    mode http
    timeout connect 5s
    timeout http-request 30s
    timeout client 300s
    timeout server 300s

listen couchdb
    bind *:5984
    option httpchk GET /_up
    http-check expect status 200
    server sc 100.64.0.1:5984 check
    server rf rf.internal:5984 check backup
`
	require.Equal(t, expectedInitial, string(config))
	require.NotContains(t, string(config), "pgsql-check")
	require.NotContains(t, string(config), "password")

	meta.Active = "rf"

	switched, err := renderCouchdbHaproxyConfig(domain.HaproxyDefaultCouchdbPort, meta)
	require.NoError(t, err)
	require.Contains(t, string(switched), "server rf rf.internal:5984 check\n")
	require.Contains(t, string(switched), "server sc 100.64.0.1:5984 check backup\n")
}

func Test_renderCouchdbHaproxyConfig_BalancedAndErrors(t *testing.T) {
	t.Parallel()

	meta := couchdbBackendsMeta{
		Active: "a",
		Backends: []couchdbBackendMeta{
			{Name: "a", Address: "a:5984", Role: int32(velez_api.CouchdbBackend_PRIMARY)},
			{Name: "b", Address: "b:5984", Role: int32(velez_api.CouchdbBackend_BALANCED)},
		},
	}

	config, err := renderCouchdbHaproxyConfig(domain.HaproxyDefaultCouchdbPort, meta)
	require.NoError(t, err)
	require.Contains(t, string(config), "balance roundrobin")
	require.Contains(t, string(config), "server a a:5984 check\n")
	require.Contains(t, string(config), "server b b:5984 check\n")

	_, err = renderCouchdbHaproxyConfig(0, meta)
	require.ErrorIs(t, err, user_errors.ErrHaproxyInvalidPort)

	_, err = renderCouchdbHaproxyConfig(5984, couchdbBackendsMeta{Active: "missing", Backends: meta.Backends})
	require.ErrorIs(t, err, user_errors.ErrHaproxyCouchdbBackendNotFound)
}

func TestCouchdbBackendTaskProtoRoundTrip(t *testing.T) {
	t.Parallel()

	port := uint32(15984)
	req := &velez_api.CreateHaproxyInstance_Request{
		Name:        "couchdb-balancer",
		Engine:      velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB,
		Port:        &port,
		PublishPort: goproto.Bool(true),
		CouchdbBackends: []*velez_api.CouchdbBackend{
			{
				Name: "sc",
				Source: &velez_api.CouchdbBackend_Endpoint{
					Endpoint: &velez_api.HaproxyConnectionTarget_Endpoint{Host: "100.64.0.1", Port: 5984},
				},
				Role: velez_api.CouchdbBackend_PRIMARY,
			},
		},
	}

	raw, err := protojson.Marshal(req)
	require.NoError(t, err)

	restored := &velez_api.CreateHaproxyInstance_Request{}

	err = protojson.Unmarshal(raw, restored)
	require.NoError(t, err)
	require.Equal(t, velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB, restored.GetEngine())
	require.Equal(t, "100.64.0.1:5984", mustCouchdbBackendAddress(t, restored.GetCouchdbBackends()[0]))
}

func mustCouchdbBackendAddress(t *testing.T, backend *velez_api.CouchdbBackend) string {
	t.Helper()

	require.Equal(t, "100.64.0.1", backend.GetEndpoint().GetHost())
	require.Equal(t, uint32(5984), backend.GetEndpoint().GetPort())

	return backend.GetEndpoint().GetHost() + ":5984"
}

func Test_CreateHaproxyTaskContext_EncodingJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := &velez_api.CreateHaproxyInstanceTaskPayload{
		Request: &velez_api.CreateHaproxyInstance_Request{
			Name:   "couch-bal",
			Engine: velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB,
			CouchdbBackends: []*velez_api.CouchdbBackend{
				{
					Name:   "managed",
					Role:   velez_api.CouchdbBackend_PRIMARY,
					Source: &velez_api.CouchdbBackend_VelezService{VelezService: "couchdb_vault"},
				},
				{
					Name: "remote",
					Role: velez_api.CouchdbBackend_BACKUP,
					Source: &velez_api.CouchdbBackend_Endpoint{
						Endpoint: &velez_api.HaproxyConnectionTarget_Endpoint{Host: "10.9.8.7", Port: 5984},
					},
				},
			},
		},
	}

	raw, err := json.Marshal(original)
	require.NoError(t, err)

	restored := &velez_api.CreateHaproxyInstanceTaskPayload{}

	err = json.Unmarshal(raw, restored)
	require.NoError(t, err)
	require.True(t, goproto.Equal(original, restored))
}
