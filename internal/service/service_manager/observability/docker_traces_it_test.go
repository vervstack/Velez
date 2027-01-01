//go:build docker_it

package observability

import (
	"bytes"
	"context"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
	collectortracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	tempoTestConfigYAML = `server:
  http_listen_port: 3200
distributor:
  receivers:
    otlp:
      protocols:
        grpc:
          endpoint: 0.0.0.0:4317
        http:
          endpoint: 0.0.0.0:4318
ingester:
  trace_idle_period: 1s
  max_block_duration: 5s
storage:
  trace:
    backend: local
    wal:
      path: /tmp/tempo/wal
    local:
      path: /tmp/tempo/blocks
`
)

func Test_IT_Alloy_TempoOTLPTraceIngestion(t *testing.T) {
	suffix := itHexSuffix(t)
	e := newItEnv(t, "")
	e.guardPreexistingManagedContainers(t)

	ctx := t.Context()

	netName := "velez_it_tempo_net_" + suffix
	e.createNetwork(t, netName)

	// 1. Real Tempo with OTLP gRPC 4317 / HTTP 4318 receivers and query API 3200.
	tempoSvcName := "tempo_it_" + suffix
	p3200 := nat.Port("3200/tcp")
	p4317 := nat.Port("4317/tcp")
	p4318 := nat.Port("4318/tcp")

	tempoCfg := &container.Config{
		Image:        "grafana/tempo:2.7.2",
		Cmd:          []string{"-config.file=/tmp/tempo-config.yaml"},
		ExposedPorts: nat.PortSet{p3200: {}, p4317: {}, p4318: {}},
		Labels: map[string]string{
			labels.VervServiceLabel:   tempoSvcName,
			labels.TempoInstanceLabel: tempoSvcName,
		},
	}
	hostCfg := &container.HostConfig{
		PortBindings: nat.PortMap{p3200: {{HostIP: localhostIP}}},
	}

	created, err := e.api.ContainerCreate(
		ctx, tempoCfg, hostCfg,
		&network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{netName: {}}},
		nil, "velez_it_tempo_"+suffix,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = e.api.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
	})

	err = writeFileToContainer(ctx, e.api, created.ID, "/tmp", "tempo-config.yaml", []byte(tempoTestConfigYAML))
	require.NoError(t, err)
	require.NoError(t, e.api.ContainerStart(ctx, created.ID, container.StartOptions{}))

	tempoInfo, err := e.api.ContainerInspect(ctx, created.ID)
	require.NoError(t, err)

	tempoPub := publishedHostPort(tempoInfo, domain.TempoDefaultPort)
	require.NotEmpty(t, tempoPub)

	tempoBase := "http://127.0.0.1:" + tempoPub
	waitHTTP200(t, tempoBase+"/ready", 60*time.Second)

	// 2. Configure plugin TracesLink to this Tempo instance (no logs/metrics backends).
	p := e.newPlugin("")
	cfg := domain.DefaultObservabilityConfig()

	cfg.TracesLink = domain.ObservabilityToolLink{Source: domain.ToolLinkSourceInstance, ServiceName: tempoSvcName}

	_, err = p.UpdateConfig(ctx, configUpdateReq(cfg))
	require.NoError(t, err)
	require.NoError(t, p.ApplyAlloy(ctx, true))

	alloyInfo := e.findAlloyInspect(t)
	alloyCfgFile, err := copyFromContainerFile(ctx, e.api, alloyInfo.ID, alloyConfigFilePath)
	require.NoError(t, err)

	alloyCfgText := string(alloyCfgFile)

	// Traces pipeline points at Tempo OTLP gRPC 4317, never query port 3200; logs/metrics omitted.
	require.Contains(t, alloyCfgText, "otelcol.exporter.otlp")
	require.Contains(t, alloyCfgText, ":4317\"")
	require.NotContains(t, alloyCfgText, "loki.source.docker")
	require.NotContains(t, alloyCfgText, "prometheus.remote_write")

	// 3. Send a real OTLP/HTTP protobuf span to Alloy's OTLP receiver.
	traceIDBytes, traceErr := hex.DecodeString(randomBytesHex(t, 16))
	require.NoError(t, traceErr)

	spanIDBytes, spanErr := hex.DecodeString(randomBytesHex(t, 8))
	require.NoError(t, spanErr)

	traceIDHex := hex.EncodeToString(traceIDBytes)
	serviceName := "it-trace-svc-" + suffix
	spanName := "it-test-span-" + suffix

	now := time.Now()
	reqMsg := &collectortracepb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{
			{
				Resource: &resourcepb.Resource{
					Attributes: []*commonpb.KeyValue{
						{
							Key:   "service.name",
							Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: serviceName}},
						},
					},
				},
				ScopeSpans: []*tracepb.ScopeSpans{
					{
						Spans: []*tracepb.Span{
							{
								TraceId:           traceIDBytes,
								SpanId:            spanIDBytes,
								Name:              spanName,
								Kind:              tracepb.Span_SPAN_KIND_INTERNAL,
								StartTimeUnixNano: uint64(now.Add(-time.Second).UnixNano()),
								EndTimeUnixNano:   uint64(now.UnixNano()),
							},
						},
					},
				},
			},
		},
	}

	payload, err := proto.Marshal(reqMsg)
	require.NoError(t, err)

	alloyOTLPHTTPPort := e.alloyPublishedPort(t, alloyInfo, domain.AlloyOtlpHttpPort)
	otlpURL := "http://127.0.0.1:" + alloyOTLPHTTPPort + "/v1/traces"

	postCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(postCtx, http.MethodPost, otlpURL, bytes.NewReader(payload))
	require.NoError(t, err)
	httpReq.Header.Set("Content-Type", "application/x-protobuf")

	httpResp, err := (&http.Client{Timeout: 15 * time.Second}).Do(httpReq)
	require.NoError(t, err)

	defer func() { _ = httpResp.Body.Close() }()

	require.Equal(t, http.StatusOK, httpResp.StatusCode)

	// 4. Tempo must ingest the span by trace ID.
	traceURL := tempoBase + "/api/v2/traces/" + traceIDHex
	require.Eventually(t, func() bool {
		code, body, err := httpGetStatus(t, traceURL)
		if err != nil || code != http.StatusOK {
			return false
		}

		return strings.Contains(body, spanName) && strings.Contains(body, serviceName)
	}, 45*time.Second, time.Second, "trace %s with service.name %s should be queryable in Tempo", traceIDHex, serviceName)

	// 5. TraceQL search by service.name (the exact predicate used in default Grafana traces template).
	startSec := strconv.FormatInt(now.Add(-5*time.Minute).Unix(), 10)
	endSec := strconv.FormatInt(now.Add(5*time.Minute).Unix(), 10)
	traceQL := `{ resource.service.name = "` + serviceName + `" }`
	q := url.Values{"q": {traceQL}, "start": {startSec}, "end": {endSec}, "limit": {"10"}}

	require.Eventually(t, func() bool {
		code, body, err := httpGetStatus(t, tempoBase+"/api/search?"+q.Encode())

		return err == nil && code == http.StatusOK && strings.Contains(body, traceIDHex)
	}, 30*time.Second, time.Second, "TraceQL search by service.name should find span trace ID")
}
