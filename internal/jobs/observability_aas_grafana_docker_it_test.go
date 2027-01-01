//go:build docker_it

package jobs_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/observabilityaas"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
)

type obsGrafanaDSItem struct {
	UID       string `json:"uid"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	IsDefault bool   `json:"isDefault"`
}

func TestObservabilityGrafanaStack_RealDocker(t *testing.T) {
	h := newObsAASHarness(t)
	ctx := t.Context()
	cli := h.cli

	bare := "g" + redisRandHex(t, 4)
	grafSvc := labels.GrafanaNamePrefix + bare
	lokiSvc := labels.LokiNamePrefix + bare
	vmSvc := labels.VictoriaMetricsNamePrefix + bare
	tempoSvc := labels.TempoNamePrefix + bare
	h.trackServices(grafSvc, lokiSvc, vmSvc, tempoSvc)

	obsStore := storage.ObservabilityOf(h.localStg)
	require.NotNil(t, obsStore)

	cfgBefore, err := obsStore.GetConfig(ctx)
	require.NoError(t, err)

	cfgBefore.MetricsTemplates.DefaultURL = "/d/custom-metrics/custom-metrics?var-service={{service}}"
	cfgBefore.MetricsTemplates.TypeOverrides = map[string]string{
		"service-custom": "/d/custom-type?var-service={{service}}",
	}
	_, err = obsStore.SaveConfig(ctx, cfgBefore)
	require.NoError(t, err)

	req := &velez_api.CreateGrafanaInstance_Request{
		Name:                   grafSvc,
		IncludeLoki:            boolPtrObsIT(true),
		IncludeVictoriaMetrics: boolPtrObsIT(true),
		IncludeTempo:           boolPtrObsIT(true),
		IncludeAlloy:           boolPtrObsIT(false),
	}

	createResp, err := h.grafana.CreateInstance(ctx, req)
	require.NoError(t, err)
	require.Equal(t, grafSvc, createResp.GetEntityId())
	require.Equal(t, jobs.CreateGrafanaInstanceAction, createResp.GetAction())
	require.Equal(t, grafSvc, req.GetName(), "prefixed caller name not mutated")

	awaitObsTask(t, ctx, h.jobsEngine, grafSvc, jobs.CreateGrafanaInstanceAction, obsTaskStackTimeout)

	grafList, err := h.grafana.ListInstances(ctx)
	require.NoError(t, err)

	grafInst := findGrafanaInstanceByName(grafList.GetInstances(), grafSvc)
	require.NotNil(t, grafInst)
	require.Equal(t, grafSvc, grafInst.GetServiceName())
	require.Equal(t, bare, grafInst.GetDisplayName())
	require.Equal(t, uint32(domain.GrafanaDefaultPort), grafInst.GetPort())
	require.NotNil(t, grafInst.ExposedPort)
	require.NotEmpty(t, grafInst.GetBrowserUrl())
	require.True(t, strings.HasPrefix(grafInst.GetBrowserUrl(), "http://"))
	require.NotNil(t, grafInst.GetCreatedAt())

	lokiList, err := h.loki.ListInstances(ctx)
	require.NoError(t, err)
	require.NotNil(t, findLokiInstanceByName(lokiList.GetInstances(), lokiSvc))

	vmList, err := h.vm.ListInstances(ctx)
	require.NoError(t, err)
	require.NotNil(t, findVMInstanceByName(vmList.GetInstances(), vmSvc))

	tempoList, err := h.tempo.ListInstances(ctx)
	require.NoError(t, err)
	require.NotNil(t, findTempoInstanceByName(tempoList.GetInstances(), tempoSvc))

	creds, err := h.grafana.GetInstanceCredentials(ctx, grafSvc)
	require.NoError(t, err)
	require.Equal(t, domain.GrafanaDefaultAdminUser, creds.GetAdminUsername())
	require.NotEmpty(t, creds.GetAdminPassword())
	require.NotNil(t, creds.ExternalEndpoint)
	require.True(t, strings.HasPrefix(creds.GetExternalEndpoint(), "http://"))
	require.True(t, strings.HasPrefix(creds.GetInternalEndpoint(), "http://"))
	require.NotEmpty(t, creds.GetBrowserUrl())

	rawList, err := protojson.Marshal(grafList.GetInstances()[0])
	require.NoError(t, err)
	require.NotContains(t, string(rawList), creds.GetAdminPassword(), "list must never contain admin password")

	grafBase := strings.TrimRight(creds.GetExternalEndpoint(), "/")
	adminUser := creds.GetAdminUsername()
	adminPass := creds.GetAdminPassword()

	code, _, err := obsHTTPGetAuth(ctx, grafBase, "/api/health", adminUser, adminPass)
	require.NoError(t, err)
	require.Equal(t, 200, code)

	code, dsBody, err := obsHTTPGetAuth(ctx, grafBase, "/api/datasources", adminUser, adminPass)
	require.NoError(t, err)
	require.Equal(t, 200, code)

	dsList := make([]obsGrafanaDSItem, 0)
	require.NoError(t, json.Unmarshal(dsBody, &dsList))

	byUID := make(map[string]obsGrafanaDSItem, len(dsList))
	for _, d := range dsList {
		byUID[d.UID] = d
	}

	lokiDS, ok := byUID["loki"]
	require.True(t, ok, "loki datasource must be provisioned")
	require.Equal(t, "loki", lokiDS.Type)
	require.Equal(t, "http://"+lokiSvc+":3100", lokiDS.URL)

	vmDS, ok := byUID["victoriametrics"]
	require.True(t, ok, "victoriametrics datasource must be provisioned")
	require.Equal(t, "prometheus", vmDS.Type)
	require.Equal(t, "http://"+vmSvc+":8428", vmDS.URL)
	require.NotContains(t, vmDS.URL, "/api/v1")
	require.True(t, vmDS.IsDefault)

	tempoDS, ok := byUID["tempo"]
	require.True(t, ok, "tempo datasource must be provisioned")
	require.Equal(t, "tempo", tempoDS.Type)
	require.Equal(t, "http://"+tempoSvc+":3200", tempoDS.URL)

	// Proxy calls run inside the Grafana container against the datasource URLs,
	// proving cross-container reachability on the environment network.
	code, _, err = obsHTTPGetAuth(ctx, grafBase, "/api/datasources/proxy/uid/loki/ready", adminUser, adminPass)
	require.NoError(t, err)
	require.Equal(t, 200, code, "Loki /ready via Grafana proxy must return 200")

	code, _, err = obsHTTPGetAuth(ctx, grafBase, "/api/datasources/proxy/uid/victoriametrics/health", adminUser, adminPass)
	require.NoError(t, err)
	require.Equal(t, 200, code, "VM /health via Grafana proxy must return 200")

	code, _, err = obsHTTPGetAuth(ctx, grafBase, "/api/datasources/proxy/uid/tempo/ready", adminUser, adminPass)
	require.NoError(t, err)
	require.Equal(t, 200, code, "Tempo /ready via Grafana proxy must return 200")

	assertGrafanaDashboardLoaded(
		t, ctx, grafBase, adminUser, adminPass, "velez-service-overview", "Velez Service Overview",
	)
	assertGrafanaDashboardLoaded(
		t, ctx, grafBase, adminUser, adminPass, "velez-postgres", "Velez PostgreSQL",
	)

	// OTLP ports on companion Tempo reachable from another container in verv network.
	grafCID := obsRootContainerID(t, ctx, cli, grafSvc)
	out4318, _ := execInObsContainer(t, ctx, cli, grafCID, []string{
		"curl", "-s", "-o", obsDevNull, "-w", "%{http_code}", "-m", "5",
		"http://" + tempoSvc + ":4318/",
	})
	require.NotEqual(t, "000", strings.TrimSpace(out4318), "OTLP HTTP 4318 reachable from Grafana container: %s", out4318)

	cfgAfter, err := obsStore.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, domain.ToolLinkSourceInstance, cfgAfter.GrafanaLink.Source)
	require.Equal(t, grafSvc, cfgAfter.GrafanaLink.ServiceName)
	require.Equal(t, lokiSvc, cfgAfter.LogsLink.ServiceName)
	require.Equal(t, vmSvc, cfgAfter.MetricsLink.ServiceName)
	require.Equal(t, tempoSvc, cfgAfter.TracesLink.ServiceName)
	require.Equal(t, "/d/custom-metrics/custom-metrics?var-service={{service}}", cfgAfter.MetricsTemplates.DefaultURL)
	require.Equal(t, "/d/custom-type?var-service={{service}}", cfgAfter.MetricsTemplates.TypeOverrides["service-custom"])
	require.Equal(t, domain.DefaultObservabilityConfig().MetricsTemplates.TypeOverrides[domain.LabelServicePgaas],
		cfgAfter.MetricsTemplates.TypeOverrides[domain.LabelServicePgaas])

	// Simulate Velez restart: fresh storage wrapper and secrets store over the same state path.
	localStg2 := local_storage.New(h.realDocker, h.stateManager, h.cfg)
	secrets2 := secrets.New(localStg2)
	grafSvc2 := observabilityaas.NewGrafana(observabilityaas.Deps{
		Storage:         localStg2,
		VervServices:    h.vervServices,
		Secrets:         secrets2,
		JobsEngine:      h.jobsEngine,
		RuntimeResolver: h.runtimes,
		Docker:          h.realDocker,
	})

	credsAfter, err := grafSvc2.GetInstanceCredentials(ctx, bare)
	require.NoError(t, err)
	require.Equal(t, creds.GetAdminPassword(), credsAfter.GetAdminPassword(),
		"fresh service + fresh secrets store reads same admin password from durable backend")

	info, err := cli.ContainerInspect(ctx, grafCID)
	require.NoError(t, err)
	require.True(t, obsHasEnv(info.Config.Env, domain.GrafanaAdminPasswordEnv, creds.GetAdminPassword()),
		"GF_SECURITY_ADMIN_PASSWORD env must carry the same password for stateless fallback")

	dropResp, err := h.grafana.DropInstance(ctx, grafSvc)
	require.NoError(t, err)
	awaitObsTask(t, ctx, h.jobsEngine, dropResp.GetEntityId(), dropResp.GetAction(), obsTaskStackTimeout)
	assertObsContainerAndVolumeGone(t, ctx, cli, grafSvc)
	require.False(t, obsVolumeExists(ctx, cli, grafSvc+"-dashboards"), "dashboards provisioning volume removed on drop")

	_, err = secrets2.Get(ctx, domain.GrafanaAdminPasswordSecretRef(bare))
	require.ErrorIs(t, err, user_errors.ErrSecretNotFound, "grafana password secret deleted on drop")

	_, err = h.grafana.GetInstanceCredentials(ctx, grafSvc)
	require.ErrorIs(t, err, user_errors.ErrObservabilityInstanceNotFound)
}

func TestObservabilityGrafanaExternalLinksOnly_RealDocker(t *testing.T) {
	h := newObsAASHarness(t)
	ctx := t.Context()

	bare := "gx" + redisRandHex(t, 4)
	grafSvc := labels.GrafanaNamePrefix + bare
	h.trackServices(grafSvc)

	obsStore := storage.ObservabilityOf(h.localStg)
	require.NotNil(t, obsStore)

	cfg, err := obsStore.GetConfig(ctx)
	require.NoError(t, err)

	cfg.LogsLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: "http://user-external-loki.internal:3100",
	}
	_, err = obsStore.SaveConfig(ctx, cfg)
	require.NoError(t, err)

	resp, err := h.grafana.CreateInstance(ctx, &velez_api.CreateGrafanaInstance_Request{
		Name: bare,
	})
	require.NoError(t, err)
	require.Equal(t, grafSvc, resp.GetEntityId())

	awaitObsTask(t, ctx, h.jobsEngine, grafSvc, jobs.CreateGrafanaInstanceAction, obsTaskStackTimeout)

	lokiList, err := h.loki.ListInstances(ctx)
	require.NoError(t, err)
	require.Nil(t, findLokiInstanceByName(lokiList.GetInstances(), labels.LokiNamePrefix+bare),
		"companion Loki must NOT be deployed when include_loki is false")

	creds, err := h.grafana.GetInstanceCredentials(ctx, bare)
	require.NoError(t, err)
	require.NotNil(t, creds.ExternalEndpoint)

	code, dsBody, err := obsHTTPGetAuth(ctx, creds.GetExternalEndpoint(), "/api/datasources",
		domain.GrafanaDefaultAdminUser, creds.GetAdminPassword())
	require.NoError(t, err)
	require.Equal(t, 200, code)

	dsList := make([]struct {
		UID string `json:"uid"`
		URL string `json:"url"`
	}, 0)
	require.NoError(t, json.Unmarshal(dsBody, &dsList))
	require.Len(t, dsList, 1, "only linked external Loki datasource should be provisioned")
	require.Equal(t, "loki", dsList[0].UID)
	require.Equal(t, "http://user-external-loki.internal:3100", dsList[0].URL)

	cfgAfter, err := obsStore.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, grafSvc, cfgAfter.GrafanaLink.ServiceName)
	require.Equal(t, "http://user-external-loki.internal:3100", cfgAfter.LogsLink.ExternalURL,
		"external LogsLink must not be clobbered by stack sync")
}

func assertGrafanaDashboardLoaded(
	t *testing.T, ctx context.Context, baseURL, user, password, wantUID, wantTitle string,
) {
	t.Helper()

	code, body, err := obsHTTPGetAuth(ctx, baseURL, "/api/dashboards/uid/"+wantUID, user, password)
	require.NoError(t, err)
	require.Equal(t, 200, code, "dashboard %s must be provisioned", wantUID)

	parsed := struct {
		Dashboard struct {
			UID        string `json:"uid"`
			Title      string `json:"title"`
			Templating struct {
				List []struct {
					Name string `json:"name"`
					Type string `json:"type"`
				} `json:"list"`
			} `json:"templating"`
		} `json:"dashboard"`
	}{}
	require.NoError(t, json.Unmarshal(body, &parsed))
	require.Equal(t, wantUID, parsed.Dashboard.UID)
	require.Equal(t, wantTitle, parsed.Dashboard.Title)
	require.Len(t, parsed.Dashboard.Templating.List, 1)
	require.Equal(t, "service", parsed.Dashboard.Templating.List[0].Name)
	require.Equal(t, "query", parsed.Dashboard.Templating.List[0].Type)
}

func findGrafanaInstanceByName(in []*velez_api.GrafanaInstance, name string) *velez_api.GrafanaInstance {
	for _, item := range in {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func boolPtrObsIT(v bool) *bool {
	return &v
}
