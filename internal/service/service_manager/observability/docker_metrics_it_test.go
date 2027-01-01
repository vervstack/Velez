//go:build docker_it

package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	itMetricsPythonScript = `import http.server

BODY = b"it_custom_metric 42\n"

class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.send_header("Content-Length", str(len(BODY)))
        self.end_headers()
        self.wfile.write(BODY)
    def log_message(self, format, *args):
        pass

http.server.HTTPServer(("0.0.0.0", 9100), Handler).serve_forever()
`
)

type vmQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  []json.RawMessage `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func queryVM(t *testing.T, vmBaseURL, expr string) (bool, []struct {
	Metric map[string]string `json:"metric"`
	Value  []json.RawMessage `json:"value"`
}) {
	t.Helper()

	q := url.Values{"query": {expr}}
	code, body, err := httpGetStatus(t, strings.TrimRight(vmBaseURL, "/")+"/api/v1/query?"+q.Encode())

	if err != nil || code != http.StatusOK {
		return false, nil
	}

	var parsed vmQueryResponse

	if json.Unmarshal([]byte(body), &parsed) != nil {
		return false, nil
	}

	return parsed.Status == "success", parsed.Data.Result
}

func Test_IT_Alloy_VM_CadvisorAndPostgresExporter(t *testing.T) {
	suffix := itHexSuffix(t)
	e := newItEnv(t, "2s")
	e.guardPreexistingManagedContainers(t)

	ctx := t.Context()

	netName := "velez_it_vm_net_" + suffix
	e.createNetwork(t, netName)

	// 1. VictoriaMetrics backend with published query port on 127.0.0.1.
	vmSvcName := "victoriametrics_it_" + suffix
	vmPort := nat.Port("8428/tcp")
	vmCfg := &container.Config{
		Image:        "victoriametrics/victoria-metrics:v1.114.0",
		ExposedPorts: nat.PortSet{vmPort: {}},
		Labels: map[string]string{
			labels.VervServiceLabel:             vmSvcName,
			labels.VictoriaMetricsInstanceLabel: vmSvcName,
		},
	}
	vmHostCfg := &container.HostConfig{
		PortBindings: nat.PortMap{vmPort: {{HostIP: localhostIP}}},
	}

	vmID := e.runContainer(t, "velez_it_vm_"+suffix, vmCfg, vmHostCfg, netName)
	vmInfo, err := e.api.ContainerInspect(ctx, vmID)
	require.NoError(t, err)

	vmPub := publishedHostPort(vmInfo, domain.VictoriaMetricsDefaultPort)
	require.NotEmpty(t, vmPub)

	vmBaseURL := "http://127.0.0.1:" + vmPub
	waitHTTP200(t, vmBaseURL+"/health", 45*time.Second)

	// 2. A metrics target container labelled with velez.metrics.port (as vervonomicon resolveLabels stamps).
	metricsSvc := "it_metrics_svc_" + suffix
	mPort := nat.Port("9100/tcp")
	mCfg := &container.Config{
		Image:        "python:3-alpine",
		Cmd:          []string{"python3", "-c", itMetricsPythonScript},
		ExposedPorts: nat.PortSet{mPort: {}},
		Labels: map[string]string{
			labels.VervServiceLabel: metricsSvc,
			labels.MetricsPortLabel: "9100",
			labels.MetricsPathLabel: "/metrics",
		},
	}
	mCreated, err := e.api.ContainerCreate(
		ctx, mCfg, nil,
		&network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{netName: {}}},
		nil, "velez_it_mtarget_"+suffix,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		rmOpts := container.RemoveOptions{Force: true, RemoveVolumes: true}

		_ = e.api.ContainerRemove(context.Background(), mCreated.ID, rmOpts)
	})
	require.NoError(t, e.api.ContainerStart(ctx, mCreated.ID, container.StartOptions{}))

	// 3. Postgres AAS container (real Postgres 18, marker label velez.pgaas).
	pgFullName := labels.PgaasNamePrefix + "it_pg_" + suffix
	barePG := "it_pg_" + suffix
	pgPort := nat.Port("5432/tcp")
	pgCfg := &container.Config{
		Image: "postgres:18",
		Env: []string{
			"POSTGRES_USER=expuser",
			"POSTGRES_PASSWORD=p@ss:w/rd!+ok",
			"POSTGRES_DB=expdb",
		},
		ExposedPorts: nat.PortSet{pgPort: {}},
		Labels: map[string]string{
			labels.VervServiceLabel:   pgFullName,
			labels.PgaasInstanceLabel: trueLabelValue,
		},
	}
	pgID := e.runContainer(t, "velez_it_pg_"+suffix, pgCfg, nil, netName)

	// 4. Plugin config links Grafana (external browser URL), VM (instance) and Logs (empty).
	p := e.newPlugin("")
	cfg := domain.DefaultObservabilityConfig()

	cfg.GrafanaLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceExternal, ExternalURL: testExtGrafanaURL,
	}
	cfg.MetricsLink = domain.ObservabilityToolLink{
		Source: domain.ToolLinkSourceInstance, ServiceName: vmSvcName,
	}

	_, err = p.UpdateConfig(ctx, configUpdateReq(cfg))
	require.NoError(t, err)
	require.NoError(t, p.ApplyAlloy(ctx, true))

	// Alloy must scrape workload metrics with service label into VM.
	require.Eventually(t, func() bool {
		ok, res := queryVM(t, vmBaseURL, `it_custom_metric{service="`+metricsSvc+`"}`)

		return ok && len(res) > 0
	}, 60*time.Second, 2*time.Second, "expected it_custom_metric with service label in VictoriaMetrics")

	// cAdvisor metrics must be relabelled to service label.
	require.Eventually(t, func() bool {
		ok, res := queryVM(t, vmBaseURL, `container_memory_working_set_bytes{service="`+metricsSvc+`"}`)

		return ok && len(res) > 0
	}, 60*time.Second, 2*time.Second, "expected container_memory_working_set_bytes{service=...} in VictoriaMetrics")

	// 5. ApplyPgMetrics(true) deploys exporter labelled velez.postgres.exporter and scrapes its metrics.
	require.NoError(t, p.ApplyPgMetrics(ctx, barePG, true))

	exporters, err := findExportersForPG(ctx, e.api, pgFullName)
	require.NoError(t, err)
	require.Len(t, exporters, 1)
	require.Equal(t, "9187", exporters[0].Labels[labels.MetricsPortLabel])
	require.Empty(t, exporters[0].Labels[labels.VervServiceLabel])
	require.Empty(t, exporters[0].Labels[labels.PgaasInstanceLabel])

	// PG root lookup by VERV_SERVICE is unaffected by exporter (exactly 1 PG root container).
	pgContainers, err := findServiceContainers(ctx, e.api, pgFullName, "", false)
	require.NoError(t, err)
	require.Len(t, pgContainers, 1)
	require.Equal(t, pgID, pgContainers[0].ID)

	// postgres-exporter metrics reach VM with service = PG service name.
	require.Eventually(t, func() bool {
		ok, res := queryVM(t, vmBaseURL, `count({__name__=~"pg_.+",service="`+pgFullName+`"})`)
		if !ok || len(res) != 1 {
			return false
		}

		return true
	}, 60*time.Second, 2*time.Second, "expected pg_* metrics labelled service="+pgFullName+" in VM")

	require.Eventually(t, func() bool {
		ok, res := queryVM(t, vmBaseURL, `pg_up{service="`+pgFullName+`"}`)

		return ok && len(res) == 1
	}, 30*time.Second, 2*time.Second, "expected pg_up{service="+pgFullName+"} = 1 in VM")

	// GetServiceObservability returns Metrics unlocked and metrics_port=9187 for PG service.
	so, err := p.GetServiceObservability(ctx, pgFullName)
	require.NoError(t, err)
	require.Equal(t,
		velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED, so.GetMetrics().GetState(),
		"reason=%s tooltip=%s", so.GetMetrics().GetReason(), so.GetMetrics().GetTooltip())
	require.EqualValues(t, domain.PostgresExporterPort, so.GetMetricsPort())

	// 6. Disable exporter -> container removed, override disabled, metrics tile signal_disabled.
	require.NoError(t, p.ApplyPgMetrics(ctx, pgFullName, false))

	exportersAfterDisable, err := findExportersForPG(ctx, e.api, pgFullName)
	require.NoError(t, err)
	require.Empty(t, exportersAfterDisable)

	soDisabled, err := p.GetServiceObservability(ctx, pgFullName)
	require.NoError(t, err)
	require.Equal(t,
		velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED, soDisabled.GetMetrics().GetState())

	// Alloy apply reconciles override=false and does not recreate disabled exporter.
	require.NoError(t, p.ApplyAlloy(ctx, true))

	stillNone, err := findExportersForPG(ctx, e.api, pgFullName)
	require.NoError(t, err)
	require.Empty(t, stillNone)

	// PG container itself was never recreated across exporter lifecycle.
	finalPGInfo, err := e.api.ContainerInspect(ctx, pgID)
	require.NoError(t, err)
	require.True(t, finalPGInfo.State.Running)
}
