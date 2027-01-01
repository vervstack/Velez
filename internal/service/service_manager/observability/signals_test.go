package observability

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
	"go.redsock.ru/toolbox"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
)

const (
	testExtGrafanaURL = "http://grafana.example.com:3000"
	testSvcName       = "my-app_1"
	testAllowOne      = "allow_one"
)

func Test_ResolveTemplateURL_Cases(t *testing.T) {
	t.Parallel()

	require.Equal(t,
		"http://grafana.local:3000/d/x?var-service=my-svc_1",
		resolveTemplateURL("http://grafana.local:3000/", "/d/x?var-service={{service}}", "my-svc_1", "service-app", "cont"),
	)
	require.Empty(t, resolveTemplateURL("", "/d/x?var-service={{service}}", "svc", "service-app", "cont"))
	require.Equal(t,
		"https://other.example.com/d/x?var-service=a-b_c",
		resolveTemplateURL("", "https://other.example.com/d/x?var-service={{service}}", "a-b_c", "service-app", "cont"),
	)
	require.Empty(t, resolveTemplateURL("http://g:3000", "grafana/d/x", "svc", "", ""))
	require.Empty(t, resolveTemplateURL("http://g:3000", "", "svc", "", ""))

	// Default Loki Explore template: literal {{service}} token inside URL-encoded JSON left param.
	lokiTmpl := domain.DefaultObservabilityConfig().LogsTemplates.DefaultURL
	lokiURL := resolveTemplateURL("http://grafana.local:3000", lokiTmpl, "svc-1_prod", "service-app", "cont-1")
	u, err := url.Parse(lokiURL)
	require.NoError(t, err)
	require.Equal(t, "grafana.local:3000", u.Host)

	leftRaw := u.Query().Get("left")
	require.NotEmpty(t, leftRaw)

	var left map[string]any

	require.NoError(t, json.Unmarshal([]byte(leftRaw), &left))

	queries, ok := left["queries"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, queries)

	q0, ok := queries[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, `{service="svc-1_prod"}`, q0["expr"])

	// Custom Explore template with literal placeholders inside URL-encoded JSON, using token technique.
	markerBody := `{"expr":"TOKEN_S|TOKEN_C|TOKEN_T"}`
	customTmpl := "/explore?" + url.Values{"left": {markerBody}}.Encode()

	customTmpl = strings.NewReplacer(
		"TOKEN_S", "{{service}}", "TOKEN_C", "{{container}}", "TOKEN_T", "{{service_type}}",
	).Replace(customTmpl)

	resolvedCustom := resolveTemplateURL("http://g:3000", customTmpl, testSvcName, "service-pgaas", "a+b c/d")
	cu, err := url.Parse(resolvedCustom)
	require.NoError(t, err)
	require.Equal(t, `{"expr":"`+testSvcName+"|a+b c/d|service-pgaas"+`"}`, cu.Query().Get("left"))
}

func Test_SelectSignalTemplate_Precedence(t *testing.T) {
	t.Parallel()

	defaults := domain.DefaultObservabilityConfig()
	tmpls := defaults.MetricsTemplates

	pgURL := selectSignalTemplate(tmpls, "", []string{domain.LabelServicePgaas})
	require.Contains(t, pgURL, "velez-postgres")

	tmpls.TypeOverrides[domain.LabelServiceApp] = "/d/app-special?var-service={{service}}"

	appURL := selectSignalTemplate(tmpls, "", []string{domain.LabelServiceApp})
	require.Equal(t, "/d/app-special?var-service={{service}}", appURL)

	fallback := selectSignalTemplate(tmpls, "", []string{domain.LabelServiceRedis})
	require.Contains(t, fallback, domain.GrafanaDashboardServiceID)

	emptyTmpls := domain.ObservabilityUrlTemplates{}
	require.Equal(t, defaults.TracesTemplates.DefaultURL,
		selectSignalTemplate(emptyTmpls, defaults.TracesTemplates.DefaultURL, []string{"service-app"}))
}

func Test_ConfigRoundTripAndValidation(t *testing.T) {
	t.Parallel()

	p := newLocalStoragePlugin(t, nil)
	ctx := t.Context()

	got, err := p.GetConfig(ctx)
	require.NoError(t, err)
	require.Contains(t, got.GetMetricsTemplates().GetDefaultUrl(), domain.GrafanaDashboardServiceID)

	cfg := domain.DefaultObservabilityConfig()

	cfg.GrafanaLink = domain.ObservabilityToolLink{Source: domain.ToolLinkSourceExternal, ExternalURL: testExtGrafanaURL}
	cfg.LogScrape.Allow = []string{" " + testAllowOne + " ", testAllowOne, ""}
	cfg.LogScrape.Deny = []string{testAllowOne, "denied"}

	updated, err := p.UpdateConfig(ctx, &velez_api.UpdateObservabilityConfig_Request{Config: configToProto(cfg)})
	require.NoError(t, err)
	require.Equal(t, applyAlloyEntityID, updated.GetEntityId())
	require.Equal(t, jobs.ApplyObservabilityConfigAction, updated.GetAction())

	// Deny wins: "allow_one" stripped from allow, kept in deny; deduplicated & trimmed.
	require.Empty(t, updated.GetConfig().GetLogScrape().GetAllow())
	require.Equal(t, []string{testAllowOne, "denied"}, updated.GetConfig().GetLogScrape().GetDeny())

	// Caller domain slices never mutated.
	origAllow := []string{" " + testAllowOne + " ", testAllowOne, ""}
	require.Equal(t, origAllow, cfg.LogScrape.Allow)

	// Invalid links and templates return typed InvalidArgument user errors.
	badLinks := []*velez_api.ObservabilityToolLink{
		{Source: "bogus", ServiceName: "x"},
		{Source: domain.ToolLinkSourceInstance},
		{Source: domain.ToolLinkSourceExternal, ExternalUrl: "ftp://grafana"},
		{Source: domain.ToolLinkSourceExternal, ExternalUrl: "grafana:3000"},
	}
	for _, link := range badLinks {
		_, updErr := p.UpdateConfig(ctx, &velez_api.UpdateObservabilityConfig_Request{
			Config: &velez_api.ObservabilityConfig{GrafanaLink: link},
		})
		require.ErrorIs(t, updErr, user_errors.ErrObservabilityInvalidLink)
		require.Equal(t, codes.InvalidArgument, status.Code(updErr))
	}

	badTemplates := []*velez_api.ObservabilityUrlTemplates{
		{DefaultUrl: "grafana/d/board"},
		{DefaultUrl: "ftp://grafana/d/board"},
		{TypeOverrides: map[string]string{domain.LabelServiceApp: "not-a-url"}},
	}
	for _, tmpl := range badTemplates {
		_, updErr := p.UpdateConfig(ctx, &velez_api.UpdateObservabilityConfig_Request{
			Config: &velez_api.ObservabilityConfig{MetricsTemplates: tmpl},
		})
		require.ErrorIs(t, updErr, user_errors.ErrObservabilityInvalidTemplate)
		require.Equal(t, codes.InvalidArgument, status.Code(updErr))
	}

	// Nil submessages do not panic.
	nilSub, err := p.UpdateConfig(ctx, &velez_api.UpdateObservabilityConfig_Request{
		Config: &velez_api.ObservabilityConfig{},
	})
	require.NoError(t, err)
	require.NotNil(t, nilSub.GetConfig())

	_, err = p.UpdateConfig(ctx, &velez_api.UpdateObservabilityConfig_Request{})
	require.ErrorIs(t, err, user_errors.ErrObservabilityConfigRequired)
}

func Test_Plugin_SetPostgresMetricsExporterEnqueuesRealTask(t *testing.T) {
	t.Parallel()

	p, st := newRealLocalPlugin(t)
	ctx := t.Context()

	resp, err := p.SetPostgresMetricsExporter(ctx, &velez_api.SetPostgresMetricsExporter_Request{
		PostgresServiceName: "mydb",
		Enabled:             true,
	})
	require.NoError(t, err)
	require.Equal(t, "pgaas_mydb", resp.GetEntityId())
	require.Equal(t, jobs.SetPgMetricsExporterAction, resp.GetAction())

	engine := jobs.NewEngine(st.Tasks(), st.Jobs())
	latest, err := engine.Latest(ctx, "pgaas_mydb", jobs.SetPgMetricsExporterAction)
	require.NoError(t, err)
	require.True(t, latest.Valid)

	raw := latest.V.Context.RawMessage

	var payload velez_api.SetPgMetricsExporterTaskPayload

	require.NoError(t, json.Unmarshal(raw, &payload))
	require.Equal(t, "pgaas_mydb", payload.GetPostgresServiceName())
	require.True(t, payload.GetEnabled())

	_, err = p.SetPostgresMetricsExporter(ctx, &velez_api.SetPostgresMetricsExporter_Request{})
	require.ErrorIs(t, err, user_errors.ErrObservabilityPostgresRequired)

	// Storage unavailable path.
	emptyP := NewPlugin(Deps{})

	_, err = emptyP.GetConfig(ctx)
	require.ErrorIs(t, err, user_errors.ErrObservabilityStorageUnavailable)
	require.Equal(t, codes.Unavailable, status.Code(err))
}

func Test_UpdateServiceObservability_PersistsOverridesAndLogScrape(t *testing.T) {
	t.Parallel()

	dockerClient, err := docker.NewClient(nil)
	require.NoError(t, err)

	cid := startRealTestContainer(t, dockerClient.Client(), testSvcName, map[string]string{
		labels.MetricsPortLabel: "9100",
		labels.OtelPortLabel:    "4317",
	})

	p, st := newRealLocalPlugin(t)
	ctx := t.Context()

	global := domain.DefaultObservabilityConfig()

	global.GrafanaLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: testExtGrafanaURL,
	}
	global.MetricsLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: "http://vm.example:8428",
	}
	global.TracesLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: "http://tempo.example",
	}
	global.LogScrape = domain.LogScrapePolicy{ScrapeByDefault: toolbox.ToPtr(true)}

	_, err = p.UpdateConfig(ctx, &velez_api.UpdateObservabilityConfig_Request{Config: configToProto(global)})
	require.NoError(t, err)

	enabled := true
	port := uint32(9100)
	scrapeEnabled := false
	req := &velez_api.UpdateServiceObservability_Request{
		ServiceKey:         testSvcName,
		MetricsPortEnabled: &enabled,
		MetricsPort:        &port,
		LogScrapeEnabled:   &scrapeEnabled,
		GrafanaLink: &velez_api.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalUrl: "https://per-svc-grafana.example.com",
		},
	}
	expectedReq := &velez_api.UpdateServiceObservability_Request{
		ServiceKey:         testSvcName,
		MetricsPortEnabled: &enabled,
		MetricsPort:        &port,
		LogScrapeEnabled:   &scrapeEnabled,
		GrafanaLink: &velez_api.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalUrl: "https://per-svc-grafana.example.com",
		},
	}

	soResp, err := p.UpdateServiceObservability(ctx, req)
	require.NoError(t, err)
	require.True(t, proto.Equal(expectedReq, req), "request mutated")
	require.NotNil(t, soResp.GetConfig())

	ovStore := localObsStore(t, st)
	ov, err := ovStore.GetServiceOverride(ctx, testSvcName)
	require.NoError(t, err)
	require.True(t, ov.HasGrafanaOverride)
	require.NotNil(t, ov.MetricsPortEnabled)
	require.True(t, *ov.MetricsPortEnabled)
	require.Equal(t, uint32(9100), ov.MetricsPort)

	savedCfg, err := ovStore.GetConfig(ctx)
	require.NoError(t, err)
	require.False(t, savedCfg.LogScrape.ShouldScrape(testSvcName, "cont"))
	require.True(t, savedCfg.LogScrape.ShouldScrape("other_svc", "cont"))

	// Verify GetServiceObservability reads real container labels + per-service Grafana browser URL override.
	so, err := p.GetServiceObservability(ctx, testSvcName)
	require.NoError(t, err)
	require.Equal(t, "https://per-svc-grafana.example.com", so.GetGrafanaBrowserUrl())
	require.EqualValues(t, 9100, so.GetMetricsPort())
	require.Equal(t,
		velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED, so.GetLogs().GetState())
	require.False(t, so.GetLogs().GetScrapingEnabled())
	require.Equal(t,
		velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED, so.GetTraces().GetState(),
		"reason=%s tooltip=%s cid=%s", so.GetTraces().GetReason(), so.GetTraces().GetTooltip(), cid)

	// Nonexistent service returns ErrObservabilityTargetNotFound.
	_, err = p.GetServiceObservability(ctx, "definitely_missing_service_xyz")
	require.ErrorIs(t, err, user_errors.ErrObservabilityTargetNotFound)
	require.Equal(t, codes.NotFound, status.Code(err))

	// Clearing overrides cleans the row and log scrape re-enabled.
	clearReq := &velez_api.UpdateServiceObservability_Request{
		ServiceKey:           testSvcName,
		ClearGrafanaOverride: true,
		ClearMetricsOverride: true,
		LogScrapeEnabled:     toolbox.ToPtr(true),
	}

	_, err = p.UpdateServiceObservability(ctx, clearReq)
	require.NoError(t, err)

	clearedOv, err := ovStore.GetServiceOverride(ctx, testSvcName)
	require.NoError(t, err)
	require.Equal(t, domain.ServiceObservabilityOverride{}, clearedOv)

	afterCfg, err := ovStore.GetConfig(ctx)
	require.NoError(t, err)
	require.True(t, afterCfg.LogScrape.ShouldScrape(testSvcName, "cont"))
}

func Test_EvaluateServiceSignals_Matrix(t *testing.T) {
	t.Parallel()

	unlocked := velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED
	disabled := velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
	notLinked := velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_NOT_LINKED

	baseCfg := domain.DefaultObservabilityConfig()

	baseCfg.GrafanaLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: testExtGrafanaURL,
	}

	baseIn := func() signalEvalInput {
		return signalEvalInput{
			cfg:               baseCfg,
			serviceKey:        testSvcName,
			typeLabels:        []string{domain.LabelServiceApp},
			containerRunning:  true,
			containerName:     "cont_" + testSvcName,
			containerLabels:   map[string]string{},
			grafanaBrowserURL: "http://127.0.0.1:3001",
		}
	}

	// 1. Not linked anywhere: all three NOT_LINKED, scraping_enabled still reflects policy.
	notLinkedCfg := domain.DefaultObservabilityConfig()

	notLinkedCfg.LogScrape.Deny = []string{testSvcName}

	notLinkedIn := signalEvalInput{
		cfg:              notLinkedCfg,
		serviceKey:       testSvcName,
		containerRunning: true,
		containerName:    "cont_x",
		containerLabels: map[string]string{
			labels.MetricsPortLabel: "9100", labels.OtelPortLabel: "4317",
		},
	}
	nlOut := evaluateServiceSignals(notLinkedIn)
	require.Equal(t, notLinked, nlOut.GetLogs().GetState())
	require.Empty(t, nlOut.GetLogs().GetUrl())
	require.False(t, nlOut.GetLogs().GetScrapingEnabled())
	require.Equal(t, "denylist", nlOut.GetLogs().GetScrapeRuleSummary())
	require.Equal(t, notLinked, nlOut.GetMetrics().GetState())
	require.Equal(t, notLinked, nlOut.GetTraces().GetState())

	// 2. Logs: default unlocked with scrape tooltip; banned -> disabled with specific tooltip & scraping_enabled=false.
	in := baseIn()

	in.cfg.LogsTemplates.DefaultURL = "" // fallback to domain default

	logsOut := evaluateServiceSignals(in)
	require.Equal(t, unlocked, logsOut.GetLogs().GetState())
	require.True(t, logsOut.GetLogs().GetScrapingEnabled())
	require.Contains(t, logsOut.GetLogs().GetTooltip(), "Grafana plugin → Log collection")
	require.Contains(t, logsOut.GetLogs().GetScrapeRuleSummary(), "default: scrape all")
	require.Contains(t, logsOut.GetLogs().GetUrl(), "/explore?")

	in.cfg.LogScrape = domain.LogScrapePolicy{ScrapeByDefault: toolbox.ToPtr(true), Deny: []string{testSvcName}}

	bannedOut := evaluateServiceSignals(in)
	require.Equal(t, disabled, bannedOut.GetLogs().GetState())
	require.False(t, bannedOut.GetLogs().GetScrapingEnabled())
	require.Contains(t, bannedOut.GetLogs().GetTooltip(), "Grafana plugin → Log collection")
	require.Equal(t, "denylist", bannedOut.GetLogs().GetScrapeRuleSummary())

	// 3. Metrics matrix.
	mIn := baseIn()
	mOut := evaluateServiceSignals(mIn)
	require.Equal(t, disabled, mOut.GetMetrics().GetState())
	require.Contains(t, mOut.GetMetrics().GetTooltip(), "metrics: true")

	mIn.containerLabels[labels.MetricsPortLabel] = "9100"
	mOut = evaluateServiceSignals(mIn)
	require.Equal(t, disabled, mOut.GetMetrics().GetState())
	require.Contains(t, mOut.GetMetrics().GetTooltip(), "VictoriaMetrics is not linked")
	require.Contains(t, mOut.GetMetrics().GetTooltip(), "9100")

	mIn.cfg.MetricsLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: "http://vm:8428",
	}
	mOut = evaluateServiceSignals(mIn)
	require.Equal(t, unlocked, mOut.GetMetrics().GetState())
	require.EqualValues(t, 9100, mOut.GetMetricsPort())

	// Override wins when .verv label absent.
	mIn.override = domain.ServiceObservabilityOverride{
		MetricsPortEnabled: toolbox.ToPtr(true), MetricsPort: 9187, MetricsPath: "/metrics",
	}
	mIn.containerLabels = map[string]string{}
	mOut = evaluateServiceSignals(mIn)
	require.Equal(t, unlocked, mOut.GetMetrics().GetState())
	require.EqualValues(t, 9187, mOut.GetMetricsPort())

	// Override explicitly disabling beats label.
	mIn.containerLabels[labels.MetricsPortLabel] = "9100"
	mIn.override = domain.ServiceObservabilityOverride{MetricsPortEnabled: toolbox.ToPtr(false)}
	mOut = evaluateServiceSignals(mIn)
	require.Equal(t, disabled, mOut.GetMetrics().GetState())

	// 4. Traces strict two conditions; env var alone never unlocks.
	tIn := baseIn()

	tIn.containerLabels["OTEL_EXPORTER_OTLP_ENDPOINT"] = "http://collector:4318"

	tOut := evaluateServiceSignals(tIn)
	require.Equal(t, disabled, tOut.GetTraces().GetState())
	require.Contains(t, tOut.GetTraces().GetTooltip(), "otel_port in .verv")

	tIn.containerLabels[labels.OtelPortLabel] = "4317"
	tOut = evaluateServiceSignals(tIn)
	require.Equal(t, disabled, tOut.GetTraces().GetState())
	require.Contains(t, tOut.GetTraces().GetTooltip(), "Tempo")
	require.Contains(t, tOut.GetTraces().GetTooltip(), "Grafana plugin")

	tIn.cfg.TracesLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: "http://tempo:3200",
	}
	tOut = evaluateServiceSignals(tIn)
	require.Equal(t, unlocked, tOut.GetTraces().GetState())

	tu, err := url.Parse(tOut.GetTraces().GetUrl())
	require.NoError(t, err)

	var traceLeft map[string]any

	require.NoError(t, json.Unmarshal([]byte(tu.Query().Get("left")), &traceLeft))
	require.NotEmpty(t, traceLeft)

	// Fallback from .verv descriptor otel_port when container label missing.
	tIn.containerLabels = map[string]string{}
	tIn.descriptorOtelPort = 4317
	tOut = evaluateServiceSignals(tIn)
	require.Equal(t, unlocked, tOut.GetTraces().GetState())

	// Container not running -> disabled with clear reason.
	tIn.containerRunning = false
	tOut = evaluateServiceSignals(tIn)
	require.Equal(t, disabled, tOut.GetTraces().GetState())
	require.Equal(t, "service container not running", tOut.GetTraces().GetReason())
}

func Test_EvaluateServiceSignals_PerServiceGrafanaOverrideAndMissingBrowserURL(t *testing.T) {
	t.Parallel()

	unlocked := velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED
	disabled := velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
	notLinked := velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_NOT_LINKED

	cfg := domain.DefaultObservabilityConfig()

	cfg.GrafanaLink = domain.ObservabilityToolLink{Source: domain.ToolLinkSourceExternal, ExternalURL: testExtGrafanaURL}

	// Per-service Grafana override clears link via Source="" -> NOT_LINKED.
	in := signalEvalInput{
		cfg: cfg,
		override: domain.ServiceObservabilityOverride{
			HasGrafanaOverride: true, GrafanaLink: domain.ObservabilityToolLink{},
		},
		serviceKey:       testSvcName,
		containerRunning: true,
		containerName:    "c1",
	}
	out := evaluateServiceSignals(in)
	require.Equal(t, notLinked, out.GetLogs().GetState())

	// Grafana linked with instance source but browser URL unknown and relative template -> disabled, scrape badge true.
	instCfg := cfg

	instCfg.GrafanaLink = domain.ObservabilityToolLink{Source: domain.ToolLinkSourceInstance, ServiceName: "grafana_1"}
	in = signalEvalInput{
		cfg:               instCfg,
		serviceKey:        testSvcName,
		containerRunning:  true,
		containerName:     "c1",
		containerLabels:   map[string]string{},
		grafanaBrowserURL: "",
	}
	out = evaluateServiceSignals(in)
	require.Equal(t, disabled, out.GetLogs().GetState())
	require.Contains(t, out.GetLogs().GetTooltip(), "publish Grafana port or set browser URL")
	require.True(t, out.GetLogs().GetScrapingEnabled())

	// Override to external per-service Grafana with browser URL works.
	overrideLink := domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: "https://svc-g.example.com",
	}

	in.override = domain.ServiceObservabilityOverride{
		HasGrafanaOverride: true,
		GrafanaLink:        overrideLink,
	}
	in.grafanaBrowserURL = "https://svc-g.example.com"
	out = evaluateServiceSignals(in)
	require.Equal(t, unlocked, out.GetLogs().GetState())
	require.Equal(t, "https://svc-g.example.com", out.GetGrafanaBrowserUrl())
	require.True(t, slices.Contains([]string{"allowlist", "default: scrape all"}, out.GetLogs().GetScrapeRuleSummary()))
}

func newRealLocalPlugin(t *testing.T) (*Plugin, storage.Storage) {
	t.Helper()

	var cfg config.Config

	cfg.Environment.LocalStatePath = t.TempDir() + "/local_state.json"

	manager := local_state.NewSecurityManager(cfg)
	require.NoError(t, manager.Start())

	dockerClient, err := docker.NewClient(nil)
	require.NoError(t, err)

	st := local_storage.New(dockerClient, manager, cfg)
	engine := jobs.NewEngine(st.Tasks(), st.Jobs())
	p := NewPlugin(Deps{Storage: st, JobsEngine: engine, Docker: dockerClient})

	return p, st
}

func newLocalStoragePlugin(t *testing.T, engine jobs.Engine) *Plugin {
	t.Helper()

	p, _ := newRealLocalPlugin(t)

	p.deps.JobsEngine = engine

	return p
}

func startRealTestContainer(
	t *testing.T, api client.APIClient, serviceName string, extraLabels map[string]string,
) string {
	t.Helper()

	port := nat.Port("9100/tcp")
	lbls := map[string]string{labels.VervServiceLabel: serviceName}

	maps.Copy(lbls, extraLabels)

	cfgSpec := &container.Config{
		Image:        "alpine:3.21",
		Cmd:          []string{"sleep", "300"},
		Labels:       lbls,
		ExposedPorts: nat.PortSet{port: {}},
	}
	h := fnv.New32a()

	_, _ = h.Write([]byte(t.Name()))

	name := "obs_test_" + strconv.FormatUint(uint64(h.Sum32()), 16)

	created, err := api.ContainerCreate(t.Context(), cfgSpec, nil, nil, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = api.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
	})

	require.NoError(t, api.ContainerStart(t.Context(), created.ID, container.StartOptions{}))

	return created.ID
}

func localObsStore(t *testing.T, st storage.Storage) storage.ObservabilityStorage {
	t.Helper()

	store := storage.ObservabilityOf(st)
	require.NotNil(t, store)

	return store
}

func Test_UpdateServiceObservability_MetricsOnlyOverrideEnqueuesAlloyApply(t *testing.T) {
	t.Parallel()

	dockerClient, err := docker.NewClient(nil)
	require.NoError(t, err)

	svcName := "obs_mtr_only"
	cid := startRealTestContainer(t, dockerClient.Client(), svcName, map[string]string{})

	p, st := newRealLocalPlugin(t)
	ctx := t.Context()

	metricsOn := true
	port := uint32(8428)
	resp, err := p.UpdateServiceObservability(ctx, &velez_api.UpdateServiceObservability_Request{
		ServiceKey:         svcName,
		MetricsPortEnabled: &metricsOn,
		MetricsPort:        &port,
	})
	require.NoError(t, err)
	require.Equal(t, jobs.ApplyObservabilityConfigAction, resp.GetAction())
	require.NotEmpty(t, resp.GetEntityId())
	require.NotEmpty(t, cid)

	engine := jobs.NewEngine(st.Tasks(), st.Jobs())
	latest, err := engine.Latest(ctx, resp.GetEntityId(), jobs.ApplyObservabilityConfigAction)
	require.NoError(t, err)
	require.True(t, latest.Valid)

	raw := latest.V.Context.RawMessage

	var payload velez_api.ApplyObservabilityConfigTaskPayload

	require.NoError(t, json.Unmarshal(raw, &payload))
	require.True(t, payload.GetForce())

	// Pure link change without metrics or scrape change does not enqueue collector reload.
	linkOnlyResp, err := p.UpdateServiceObservability(ctx, &velez_api.UpdateServiceObservability_Request{
		ServiceKey: svcName,
		GrafanaLink: &velez_api.ObservabilityToolLink{
			Source:      domain.ToolLinkSourceExternal,
			ExternalUrl: "https://other-grafana.example.com",
		},
	})
	require.NoError(t, err)
	require.Empty(t, linkOnlyResp.GetAction())
}
