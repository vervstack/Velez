package jobs

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

const (
	unitLokiSvc  = "loki_unit"
	unitTempoSvc = "tempo_unit"
	unitGrafSvc  = "grafana_unit"
	unitVMURL    = "http://victoriametrics_unit:8428"
	unitLokiURL  = "http://loki_unit:3100"
	unitTempoURL = "http://tempo_unit:3200"
	unitEnvPROD  = "PROD"
)

type unitObsBoxes struct{}

func (unitObsBoxes) GetBox(_ context.Context, name string) (verv.Box, error) {
	b := verv.Box{Name: name, Cpu: 1, RamMb: 512}

	return b, nil
}

func (unitObsBoxes) ListBoxes(_ context.Context) ([]verv.Box, error) {
	out := []verv.Box{{Name: "small", Cpu: 1, RamMb: 512}}

	return out, nil
}

func TestObservabilityHandlers_ActionContextBuildJobsDeterministic(t *testing.T) {
	t.Parallel()

	cases := []struct {
		action  string
		handler TaskHandler
	}{
		{CreateGrafanaInstanceAction, NewCreateGrafanaInstanceHandler(ObservabilityAASJobsDeps{})},
		{DropGrafanaInstanceAction, NewDropGrafanaInstanceHandler(ObservabilityAASJobsDeps{})},
		{CreateLokiInstanceAction, NewCreateLokiInstanceHandler(ObservabilityAASJobsDeps{})},
		{DropLokiInstanceAction, NewDropLokiInstanceHandler(ObservabilityAASJobsDeps{})},
		{CreateVictoriaMetricsInstanceAction, NewCreateVictoriaMetricsInstanceHandler(ObservabilityAASJobsDeps{})},
		{DropVictoriaMetricsInstanceAction, NewDropVictoriaMetricsInstanceHandler(ObservabilityAASJobsDeps{})},
		{CreateTempoInstanceAction, NewCreateTempoInstanceHandler(ObservabilityAASJobsDeps{})},
		{DropTempoInstanceAction, NewDropTempoInstanceHandler(ObservabilityAASJobsDeps{})},
	}

	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			t.Parallel()

			h := tc.handler
			require.Equal(t, tc.action, h.Action())

			ctx1 := h.NewContext()
			require.NotNil(t, ctx1)

			first := h.BuildJobs(ctx1)
			second := h.BuildJobs(h.NewContext())

			require.NotEmpty(t, first)
			require.Equal(t, jobNamesOf(first), jobNamesOf(second), "BuildJobs must be deterministic across calls")

			encoded, err := json.Marshal(ctx1)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), "password")
		})
	}
}

func TestGrafanaStackBuildJobs_IncludesEnabledCompanionsAndSyncSteps(t *testing.T) {
	t.Parallel()

	req := &velez_api.CreateGrafanaInstance_Request{
		Name:                   "main",
		IncludeLoki:            boolPtrJobs(true),
		IncludeVictoriaMetrics: boolPtrJobs(true),
		IncludeTempo:           boolPtrJobs(false),
		IncludeAlloy:           boolPtrJobs(true),
	}
	p := &velez_api.CreateGrafanaInstanceTaskPayload{Request: req, LinkPlugin: true}

	h := NewCreateGrafanaInstanceHandler(ObservabilityAASJobsDeps{})
	jobsList := h.BuildJobs(p)
	names := jobNamesOf(jobsList)

	require.Contains(t, names, "plan_grafana_stack")
	require.Contains(t, names, "deploy_loki_companion")
	require.Contains(t, names, "wait_loki_companion")
	require.Contains(t, names, "deploy_victoriametrics_companion")
	require.NotContains(t, names, "deploy_tempo_companion")
	require.NotContains(t, names, "wait_tempo_companion")
	require.Contains(t, names, "deploy_grafana")
	require.Contains(t, names, "sync_plugin_links")
	require.Contains(t, names, "enqueue_observability_apply")
	require.Less(t, slices.Index(names, "deploy_loki_companion"), slices.Index(names, "deploy_grafana"))

	planJob := jobsList[0].Job
	err := planJob.Do(t.Context())
	require.NoError(t, err)
	require.Equal(t, "http://loki_main:3100", p.GetLokiInternalUrl())
	require.Equal(t, "http://victoriametrics_main:8428", p.GetVmInternalUrl())
	require.Empty(t, p.GetTempoServiceName())
}

func TestBuildGrafanaDatasourceYAML_FixedUIDsAndVMBaseURL(t *testing.T) {
	t.Parallel()

	eps := grafanaDatasourceEndpoints{
		LokiURL:  unitLokiURL + "/",
		VMURL:    unitVMURL + "/api/v1",
		TempoURL: unitTempoURL,
	}

	raw, err := buildGrafanaDatasourceYAML(eps)
	require.NoError(t, err)

	parsed := grafanaDatasourceFileYAML{}

	err = yaml.Unmarshal(raw, &parsed)
	require.NoError(t, err)
	require.Equal(t, 1, parsed.APIVersion)
	require.Len(t, parsed.Datasources, 3)

	require.Equal(t, grafanaDatasourceUIDLoki, parsed.Datasources[0].UID)
	require.Equal(t, "loki", parsed.Datasources[0].Type)
	require.Equal(t, unitLokiURL, parsed.Datasources[0].URL)

	vmItem := parsed.Datasources[1]
	require.Equal(t, "victoriametrics", vmItem.UID)
	require.Equal(t, "prometheus", vmItem.Type)
	require.Equal(t, unitVMURL, vmItem.URL)
	require.NotContains(t, vmItem.URL, "/api/v1")
	require.True(t, vmItem.IsDefault)

	require.Equal(t, "tempo", parsed.Datasources[2].UID)
	require.Equal(t, "tempo", parsed.Datasources[2].Type)
	require.Equal(t, unitTempoURL, parsed.Datasources[2].URL)

	for _, item := range parsed.Datasources {
		require.Equal(t, "proxy", item.Access)
	}

	wantUIDs := []string{grafanaDatasourceUIDLoki, grafanaDatasourceUIDVM, grafanaDatasourceUIDTemp}
	require.Equal(t, wantUIDs, grafanaDatasourceUIDs(eps))

	emptyYAML, err := buildGrafanaDatasourceYAML(grafanaDatasourceEndpoints{})
	require.NoError(t, err)

	emptyParsed := grafanaDatasourceFileYAML{}

	err = yaml.Unmarshal(emptyYAML, &emptyParsed)
	require.NoError(t, err)
	require.Empty(t, emptyParsed.Datasources)

	plain := grafanaProvisioningPlain(raw)
	require.Len(t, plain, 4)
	require.Equal(t, grafanaDatasourcesProvisionPath, plain[0].GetPath())
	require.Equal(t, grafanaDashboardsProvisionPath, plain[1].GetPath())
	require.Equal(t, "/etc/grafana/provisioning/dashboards/json/velez-service-overview.json", plain[2].GetPath())
	require.Equal(t, "/etc/grafana/provisioning/dashboards/json/velez-postgres.json", plain[3].GetPath())
	require.True(t, json.Valid(plain[2].GetContent()))
	require.True(t, json.Valid(plain[3].GetContent()))
	require.Contains(t, string(plain[1].GetContent()), "allowUiUpdates: true")
	require.Contains(t, string(plain[1].GetContent()), "foldersFromFilesStructure: false")
}

type unitDashVar struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	AllValue   string `json:"allValue"`
	Definition string `json:"definition"`
	Query      struct {
		Query string `json:"query"`
	} `json:"query"`
}

type unitDashTarget struct {
	Expr string `json:"expr"`
}

type unitDashPanel struct {
	Targets []unitDashTarget `json:"targets"`
}

type unitDashDoc struct {
	UID        string `json:"uid"`
	Title      string `json:"title"`
	Templating struct {
		List []unitDashVar `json:"list"`
	} `json:"templating"`
	Panels []unitDashPanel `json:"panels"`
}

func TestEmbeddedDashboards_MatchMetricLabelContract(t *testing.T) {
	t.Parallel()

	overview := parseUnitDash(t, grafanaDashboardServiceJSON)
	require.Equal(t, "velez-service-overview", overview.UID)
	require.Equal(t, "Velez Service Overview", overview.Title)
	requireServiceQueryVar(t, overview)

	overviewExprs := unitDashExprs(overview)
	require.Contains(t, overviewExprs, `rate(container_cpu_usage_seconds_total{service=~"$service"}[5m])`)
	require.Contains(t, overviewExprs, `container_memory_working_set_bytes{service=~"$service"}`)
	require.Contains(t, overviewExprs, `rate(container_network_receive_bytes_total{service=~"$service"}[5m])`)
	require.Contains(t, overviewExprs, `rate(container_network_transmit_bytes_total{service=~"$service"}[5m])`)
	require.Contains(t, overviewExprs, `changes(container_start_time_seconds{service=~"$service"}[24h])`)

	pgDash := parseUnitDash(t, grafanaDashboardPostgresJSON)
	require.Equal(t, "velez-postgres", pgDash.UID)
	require.Equal(t, "Velez PostgreSQL", pgDash.Title)
	requireServiceQueryVar(t, pgDash)

	pgExprs := unitDashExprs(pgDash)
	require.True(t, unitAnyExprContains(pgExprs, "pg_stat_database_numbackends{service=~\"$service\"}"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_stat_database_xact_commit"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_stat_database_xact_rollback"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_stat_database_blks_hit"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_stat_database_blks_read"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_stat_database_deadlocks"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_database_size_bytes"))
	require.True(t, unitAnyExprContains(pgExprs, "pg_locks_count"))
}

func parseUnitDash(t *testing.T, raw []byte) unitDashDoc {
	t.Helper()

	d := unitDashDoc{}

	err := json.Unmarshal(raw, &d)
	require.NoError(t, err)

	return d
}

func requireServiceQueryVar(t *testing.T, d unitDashDoc) {
	t.Helper()

	require.Len(t, d.Templating.List, 1)

	v := d.Templating.List[0]

	require.Equal(t, "service", v.Name)
	require.Equal(t, "query", v.Type)
	require.Equal(t, "label_values(service)", v.Query.Query)
	require.Equal(t, ".*", v.AllValue)
}

func unitDashExprs(d unitDashDoc) []string {
	exprs := make([]string, 0)

	for _, p := range d.Panels {
		for _, target := range p.Targets {
			if target.Expr != "" {
				exprs = append(exprs, target.Expr)
			}
		}
	}

	return exprs
}

func unitAnyExprContains(exprs []string, needle string) bool {
	for _, e := range exprs {
		if strings.Contains(e, needle) {
			return true
		}
	}

	return false
}

func TestApplyStackLinksToConfig_PreservesUserOverrides(t *testing.T) {
	t.Parallel()

	existing := domain.ObservabilityConfig{
		GrafanaLink: domain.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalURL: "http://external-grafana:3000",
		},
		LogsLink: domain.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalURL: "http://external-loki:3100",
		},
		MetricsTemplates: domain.ObservabilityUrlTemplates{
			DefaultURL:    "/custom/metrics?var-service={{service}}",
			TypeOverrides: map[string]string{"service-pgaas": "/custom/pg?var-service={{service}}"},
		},
	}

	in := stackLinkInputs{
		linkPlugin: false, grafanaService: unitGrafSvc,
		lokiService: unitLokiSvc, vmService: "victoriametrics_unit", tempoService: unitTempoSvc,
		enableLoki: true, enableVM: true, enableTempo: true,
	}

	out := applyStackLinksToConfig(existing, in)
	require.Equal(t, existing.GrafanaLink, out.GrafanaLink, "external Grafana link not clobbered when linkPlugin false")
	require.Equal(t, existing.LogsLink, out.LogsLink, "external Logs link not clobbered")
	require.Equal(t, domain.ToolLinkSourceInstance, out.MetricsLink.Source)
	require.Equal(t, "victoriametrics_unit", out.MetricsLink.ServiceName)
	require.Equal(t, unitTempoSvc, out.TracesLink.ServiceName)
	require.Equal(t, existing.MetricsTemplates.DefaultURL, out.MetricsTemplates.DefaultURL)
	require.Equal(t, "/custom/pg?var-service={{service}}", out.MetricsTemplates.TypeOverrides["service-pgaas"])
	require.NotEmpty(t, out.LogsTemplates.DefaultURL)
	require.NotEmpty(t, out.TracesTemplates.DefaultURL)
	require.Equal(t, "/custom/metrics?var-service={{service}}", existing.MetricsTemplates.DefaultURL)

	in.linkPlugin = true

	linked := applyStackLinksToConfig(existing, in)
	require.Equal(t, unitGrafSvc, linked.GrafanaLink.ServiceName)
	require.Equal(t, domain.ToolLinkSourceInstance, linked.GrafanaLink.Source)
}

func TestResolveObsBackendRequest_PortsNetworkLabelsVolumes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	boxes := unitObsBoxes{}

	paramsUnpub := obsDeployParams{
		serviceName: unitTempoSvc, bareName: "unit", envName: unitEnvPROD,
		publish: false,
	}

	_, reqUnpub, err := resolveObsBackendRequest(ctx, boxes, tempoObsSpec, paramsUnpub)
	require.NoError(t, err)
	require.Empty(t, reqUnpub.GetSettings().GetPorts(), "unpublished Tempo must not publish 4317/4318 to host")
	require.Equal(t, unitTempoSvc, reqUnpub.GetLabels()[labels.VervServiceLabel])
	require.Equal(t, unitTempoSvc, reqUnpub.GetLabels()[labels.TempoInstanceLabel])
	require.NotEmpty(t, reqUnpub.GetLabels()[labels.TempoInstanceLabel])
	require.Equal(t, unitTempoSvc+"-data", reqUnpub.GetSettings().GetVolumes()[0].GetVolumeName())
	require.True(t, hasVervNetworkAlias(reqUnpub, unitTempoSvc))

	paramsPub := obsDeployParams{
		serviceName: unitTempoSvc, bareName: "unit", envName: unitEnvPROD,
		publish: true, hostPort: 53210,
	}

	_, reqPub, err := resolveObsBackendRequest(ctx, boxes, tempoObsSpec, paramsPub)
	require.NoError(t, err)
	require.Len(t, reqPub.GetSettings().GetPorts(), 1)
	require.Equal(t, uint32(3200), reqPub.GetSettings().GetPorts()[0].GetServicePortNumber())
	require.Equal(t, uint32(53210), reqPub.GetSettings().GetPorts()[0].GetExposedTo())
}

func jobNamesOf(list []NamedJob) []string {
	names := make([]string, 0, len(list))
	for _, j := range list {
		names = append(names, j.Name)
	}

	return names
}

func hasVervNetworkAlias(req *velez_api.CreateSmerd_Request, alias string) bool {
	for _, n := range req.GetSettings().GetNetwork() {
		if n.GetNetworkName() == env.VervNetwork && slices.Contains(n.GetAliases(), alias) {
			return true
		}
	}

	return false
}

func boolPtrJobs(v bool) *bool {
	return &v
}

func Test_TempoConfigYAML_CutsIdleTracesForPromptTraceQLSearch(t *testing.T) {
	cfg := struct {
		Ingester struct {
			TraceIdlePeriod  time.Duration `yaml:"trace_idle_period"`
			MaxBlockDuration time.Duration `yaml:"max_block_duration"`
		} `yaml:"ingester"`
	}{}

	err := yaml.Unmarshal([]byte(tempoConfigYAML), &cfg)
	require.NoError(t, err)
	require.Equal(t, time.Second, cfg.Ingester.TraceIdlePeriod)
	require.Equal(t, 5*time.Second, cfg.Ingester.MaxBlockDuration)
}
