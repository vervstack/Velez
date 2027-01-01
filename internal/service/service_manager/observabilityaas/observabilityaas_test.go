package observabilityaas

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/sqlc-dev/pqtype"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
)

const (
	testObsBare    = "main"
	testGrafanaSvc = "grafana_main"
	testLokiSvc    = "loki_main"
)

func TestObservabilityCreateValidate_DefaultPublishAndNormalization(t *testing.T) {
	t.Parallel()

	cases := []struct {
		spec      engineSpec
		inputName string
		isPub     *bool
		wantBare  string
		wantSvc   string
		wantPub   bool
	}{
		{spec: grafanaEngineSpec, inputName: testObsBare, wantBare: testObsBare, wantSvc: testGrafanaSvc, wantPub: true},
		{spec: grafanaEngineSpec, inputName: testGrafanaSvc, wantBare: testObsBare, wantSvc: testGrafanaSvc, wantPub: true},
		{spec: lokiEngineSpec, inputName: testObsBare, wantBare: testObsBare, wantSvc: testLokiSvc, wantPub: false},
		{spec: lokiEngineSpec, inputName: testLokiSvc, wantBare: testObsBare, wantSvc: testLokiSvc, wantPub: false},
		{spec: victoriaMetricsEngineSpec, inputName: "victoriametrics_main",
			wantBare: testObsBare, wantSvc: "victoriametrics_main", wantPub: false},
		{spec: tempoEngineSpec, inputName: "tempo_main", wantBare: testObsBare, wantSvc: "tempo_main", wantPub: false},
		{
			spec: grafanaEngineSpec, inputName: testObsBare, isPub: boolPtrObs(false),
			wantBare: testObsBare, wantSvc: testGrafanaSvc, wantPub: false,
		},
		{
			spec: lokiEngineSpec, inputName: testObsBare, isPub: boolPtrObs(true),
			wantBare: testObsBare, wantSvc: testLokiSvc, wantPub: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.wantSvc, func(t *testing.T) {
			t.Parallel()

			c := newBackendCore(Deps{}, tc.spec)
			bare, serviceName, publish, err := c.validateCreate(tc.inputName, tc.isPub, nil)
			require.NoError(t, err)
			require.Equal(t, tc.wantBare, bare)
			require.Equal(t, tc.wantSvc, serviceName)
			require.Equal(t, tc.wantPub, publish)
		})
	}
}

func TestObservabilityValidateCreate_RejectsBadNameAndPort(t *testing.T) {
	t.Parallel()

	for _, spec := range []engineSpec{grafanaEngineSpec, lokiEngineSpec, victoriaMetricsEngineSpec, tempoEngineSpec} {
		c := newBackendCore(Deps{}, spec)
		_, _, _, err := c.validateCreate("", nil, nil)
		require.Error(t, err)

		_, _, _, err = c.validateCreate("bad name!", nil, nil)
		require.Error(t, err)

		_, _, _, err = c.validateCreate(testObsBare, boolPtrObs(false), proto.Uint32(12345))
		require.ErrorIs(t, err, user_errors.ErrPublishPortDisabled)

		_, _, _, err = c.validateCreate(testObsBare, boolPtrObs(true), proto.Uint32(0))
		require.ErrorIs(t, err, user_errors.ErrPublishPortInvalid)
	}
}

func TestObservabilityCreatePayloadBuilders_DoNotMutateCaller(t *testing.T) {
	t.Parallel()

	lokiPub := true
	lokiReq := &velez_api.CreateLokiInstance_Request{
		Name:            "loki_" + testObsBare,
		IsPortPublished: &lokiPub,
	}
	lokiBefore := proto.Clone(lokiReq)

	rawLoki, err := buildLokiCreatePayload(lokiReq, testObsBare, boolPtrObs(false))
	require.NoError(t, err)
	require.True(t, proto.Equal(lokiBefore, lokiReq), "caller request must not be mutated")

	lokiPayload, ok := rawLoki.(*velez_api.CreateLokiInstanceTaskPayload)
	require.True(t, ok)
	require.Equal(t, testObsBare, lokiPayload.GetRequest().GetName())
	require.False(t, lokiPayload.GetRequest().GetIsPortPublished())

	grafReq := &velez_api.CreateGrafanaInstance_Request{
		Name:                   "grafana_" + testObsBare,
		IncludeLoki:            boolPtrObs(true),
		IncludeVictoriaMetrics: boolPtrObs(true),
		IncludeTempo:           boolPtrObs(true),
	}
	grafBefore := proto.Clone(grafReq)

	rawGraf, err := buildGrafanaCreatePayload(t.Context(), nil, grafReq, testObsBare, boolPtrObs(true))
	require.NoError(t, err)
	require.True(t, proto.Equal(grafBefore, grafReq), "caller grafana request must not be mutated")

	grafPayload, ok := rawGraf.(*velez_api.CreateGrafanaInstanceTaskPayload)
	require.True(t, ok)
	require.True(t, grafPayload.GetLinkPlugin())
	require.Equal(t, testLokiSvc, grafPayload.GetLokiServiceName())
	require.Equal(t, "victoriametrics_main", grafPayload.GetVmServiceName())
	require.Equal(t, "tempo_main", grafPayload.GetTempoServiceName())

	rawBytes, err := json.Marshal(grafPayload)
	require.NoError(t, err)
	require.NotContains(t, string(rawBytes), "GF_SECURITY_ADMIN_PASSWORD")
}

func TestObservabilityTaskPayloads_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	lokiReq := &velez_api.CreateLokiInstance_Request{Name: testObsBare}
	orig := &velez_api.CreateLokiInstanceTaskPayload{
		Request: lokiReq, ExposedPort: proto.Uint32(43210), PortReservationId: "res-1",
	}

	encoded, err := json.Marshal(orig)
	require.NoError(t, err)

	restored := &velez_api.CreateLokiInstanceTaskPayload{}

	err = json.Unmarshal(encoded, restored)
	require.NoError(t, err)
	require.True(t, proto.Equal(orig, restored))

	grafOrig := &velez_api.CreateGrafanaInstanceTaskPayload{
		Request:    &velez_api.CreateGrafanaInstance_Request{Name: testObsBare, IncludeLoki: boolPtrObs(true)},
		LinkPlugin: true, LokiServiceName: testLokiSvc, LokiInternalUrl: "http://loki_main:3100",
	}
	grafBytes, err := json.Marshal(grafOrig)
	require.NoError(t, err)

	grafRestored := &velez_api.CreateGrafanaInstanceTaskPayload{}

	err = json.Unmarshal(grafBytes, grafRestored)
	require.NoError(t, err)
	require.True(t, proto.Equal(grafOrig, grafRestored))
}

func TestIsRootObsContainer_StrictLabelSelection(t *testing.T) {
	t.Parallel()

	spec := lokiEngineSpec
	good := container.Summary{
		Names:  []string{"/some-unrelated-name"},
		Labels: map[string]string{labels.VervServiceLabel: testLokiSvc, labels.LokiInstanceLabel: testLokiSvc},
	}
	require.True(t, isRootObsContainer(good, spec))

	cases := []map[string]string{
		{labels.VervServiceLabel: "", labels.LokiInstanceLabel: testLokiSvc},
		{labels.VervServiceLabel: testLokiSvc, labels.LokiInstanceLabel: ""},
		{labels.VervServiceLabel: testLokiSvc, labels.LokiInstanceLabel: testLokiSvc, labels.Sidecar: "true"},
		{labels.VervServiceLabel: testGrafanaSvc, labels.LokiInstanceLabel: testGrafanaSvc},
		{labels.VervServiceLabel: testLokiSvc},
	}
	for _, lbls := range cases {
		require.False(t, isRootObsContainer(container.Summary{Labels: lbls}, spec), "labels %v must not match", lbls)
	}
}

func TestObsInstanceMappingFields(t *testing.T) {
	t.Parallel()

	now := time.Now()
	summary := container.Summary{
		ID: "abc123", State: "running", Created: now.Unix(),
		Ports: []container.Port{
			{PrivatePort: 3000, Type: "tcp", PublicPort: 54321},
			{PrivatePort: 3000, Type: "udp", PublicPort: 54322},
		},
		Labels: map[string]string{
			labels.VervServiceLabel: testGrafanaSvc, labels.GrafanaInstanceLabel: testGrafanaSvc,
		},
	}

	ref := obsRefFromSummary(summary, "PROD", grafanaEngineSpec, nil)
	out := grafanaInstanceFromRef(ref, "http://localhost:54321")

	require.Equal(t, testGrafanaSvc, out.GetName())
	require.Equal(t, testGrafanaSvc, out.GetServiceName())
	require.Equal(t, testObsBare, out.GetDisplayName())
	require.Equal(t, uint32(3000), out.GetPort())
	require.Equal(t, uint32(54321), out.GetExposedPort())
	require.Equal(t, "running", out.GetStatus())
	require.Equal(t, now.Unix(), out.GetCreatedAt().AsTime().Unix())
	require.Equal(t, "http://localhost:54321", out.GetBrowserUrl())

	raw, err := protojson.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "admin_password")
}

func TestCompanionProvisioningMatchesAndStatusMapping(t *testing.T) {
	t.Parallel()

	ctxJSON, err := json.Marshal(&velez_api.CreateGrafanaInstanceTaskPayload{
		Request:         &velez_api.CreateGrafanaInstance_Request{Name: testObsBare},
		LokiServiceName: testLokiSvc,
	})
	require.NoError(t, err)

	entry := jobs.ProvisioningEntry{Task: tasks_queries.VelezTask{
		ID: 42, EntityID: testGrafanaSvc, Action: jobs.CreateGrafanaInstanceAction,
		Status:  tasks_queries.VelezTaskStatusRUNNING,
		Context: pqtype.NullRawMessage{RawMessage: ctxJSON, Valid: true},
	}}

	require.True(t, companionProvisioningMatches(entry, lokiEngineSpec))
	require.False(t, companionProvisioningMatches(entry, victoriaMetricsEngineSpec))

	entry.Task.Status = tasks_queries.VelezTaskStatusFAILED
	require.False(t, companionProvisioningMatches(entry, lokiEngineSpec), "only active stack tasks reported")

	pbTask := provisioningEntryToPb(jobs.ProvisioningEntry{Task: tasks_queries.VelezTask{
		ID: 1, EntityID: "grafana_x", Action: jobs.CreateGrafanaInstanceAction,
		Status: tasks_queries.VelezTaskStatusPENDING, UpdatedAt: time.Unix(100, 0),
	}})
	require.Equal(t, velez_api.ProvisioningTask_PENDING, pbTask.GetStatus())
	require.Nil(t, pbTask.Error)

	require.Equal(t, uint32(3000), uint32(grafanaEngineSpec.containerPort))
}

func boolPtrObs(v bool) *bool {
	return &v
}

func TestListInstancesProvisioning_IncludesMatchingGrafanaStackCompanions(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	tasksStg := local_storage.NewTasksStorage()
	jobsStg := local_storage.NewJobsStorage()
	engine := jobs.NewEngine(tasksStg, jobsStg)

	registry := jobs.NewRegistry()
	registry.Register(jobs.NewCreateGrafanaInstanceHandler(jobs.ObservabilityAASJobsDeps{}))
	registry.Register(jobs.NewCreateLokiInstanceHandler(jobs.ObservabilityAASJobsDeps{}))
	registry.Register(jobs.NewCreateVictoriaMetricsInstanceHandler(jobs.ObservabilityAASJobsDeps{}))
	engine.SetRegistry(registry)

	stackPayload := &velez_api.CreateGrafanaInstanceTaskPayload{
		Request: &velez_api.CreateGrafanaInstance_Request{
			Name: "main", IncludeLoki: boolPtrObs(true),
		},
		LokiServiceName: "loki_main",
		LinkPlugin:      true,
	}
	_, err := engine.Enqueue(ctx, testGrafanaSvc, jobs.CreateGrafanaInstanceAction, stackPayload)
	require.NoError(t, err)

	lokiPayload := &velez_api.CreateLokiInstanceTaskPayload{
		Request: &velez_api.CreateLokiInstance_Request{Name: "solo"},
	}

	_, err = engine.Enqueue(ctx, "loki_solo", jobs.CreateLokiInstanceAction, lokiPayload)
	require.NoError(t, err)

	lokiSvc := NewLoki(Deps{JobsEngine: engine})
	lokiList, err := lokiSvc.ListInstances(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(0), lokiList.GetTotal())

	provEntities := make([]string, 0, len(lokiList.GetProvisioning()))
	for _, pt := range lokiList.GetProvisioning() {
		provEntities = append(provEntities, pt.GetEntityId())
		require.NotEmpty(t, pt.GetJobs(), "registered handler job breakdown attached")
	}

	require.Contains(t, provEntities, testGrafanaSvc, "active Grafana stack task providing Loki companion is listed")
	require.Contains(t, provEntities, "loki_solo")
	require.Len(t, lokiList.GetProvisioning(), 2)

	vmSvc := NewVictoriaMetrics(Deps{JobsEngine: engine})
	vmList, err := vmSvc.ListInstances(ctx)
	require.NoError(t, err)
	require.Empty(t, vmList.GetProvisioning(), "VM list excludes Grafana stack task that only deploys Loki")
}
