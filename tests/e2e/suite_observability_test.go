//go:build e2e_full

package e2e

import (
	"archive/tar"
	"bytes"
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/build"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	collectortracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	clusterenv "go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	obsSignalUnlocked = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED
	obsSignalDisabled = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED

	obsQueryKey    = "query"
	obsLimitKey    = "limit"
	obsStartKey    = "start"
	obsEndKey      = "end"
	obsStateActive = "running"

	obsApplyEntityID    = "observability_config_apply"
	obsAlloyDataVolume  = "velez_alloy_data"
	obsCadvisorLabel    = "velez.observability.cadvisor"
	obsExporterForLabel = "velez.postgres.exporter.for"
	obsMetricsTemplate  = "/d/obs-custom/obs-custom?var-service={{service}}"
	obsLogsTemplate     = "/explore?obs_custom=1&service={{service}}"
	obsVMImage          = "victoriametrics/victoria-metrics:v1.115.0"
	obsAlpineImage      = "alpine:3.24.2"
	obsDropMarker       = "obs_custom=1"

	obsPgContainerPort = 5432
	obsRandomHexBytes  = 4
	obsTraceIDBytes    = 16
	obsSpanIDBytes     = 8

	obsServiceReadyWait = 3 * time.Minute
	obsScrapeWait       = 90 * time.Second
	obsPGScrapeWait     = 2 * time.Minute
	obsTraceWait        = 60 * time.Second
	obsTraceSearchWait  = 3 * time.Minute
	obsPollEvery        = 2 * time.Second
	obsScrapeTick       = 3 * time.Second
	obsStallWindow      = 6 * time.Second
	obsLogRecentWindow  = 8 * time.Second

	obsCleanupTimeout  = 3 * time.Minute
	obsCleanupTaskWait = 40 * time.Second
)

//nolint:forbidigo // package-private test sentinel, never user-facing
var errObsUnexpectedStatus = rerrors.New("unexpected HTTP status code")

type obsCleanupPlan struct {
	graf     string
	loki     string
	vm       string
	tempo    string
	pg       string
	services []string
}

type obsTileSubjects struct {
	grafFull  string
	lokiFull  string
	vmFull    string
	tempoFull string
	svcA      string
	svcB      string
	svcEnv    string
	svcMtr    string
	svcVerv   string
	markerA   string
	markerB   string
}

type obsLokiQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Values [][]string `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

type obsVMQueryResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string `json:"metric"`
			Value  []json.RawMessage `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

type obsGrafanaDatasource struct {
	UID  string `json:"uid"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

type obsGrafanaDashboard struct {
	Dashboard struct {
		Title string `json:"title"`
		UID   string `json:"uid"`
	} `json:"dashboard"`
}

func obsHexSuffix(t *testing.T) string {
	t.Helper()

	buf := make([]byte, obsRandomHexBytes)

	_, err := crand.Read(buf)
	require.NoError(t, err)

	return hex.EncodeToString(buf)
}

func obsObservabilityAPI(env *TestEnvironment) velez_api.ObservabilityAPIClient {
	return velez_api.NewObservabilityAPIClient(env.grpcConn)
}

func obsGrafanaAPI(env *TestEnvironment) velez_api.GrafanaAPIClient {
	return velez_api.NewGrafanaAPIClient(env.grpcConn)
}

func obsLokiAPI(env *TestEnvironment) velez_api.LokiAPIClient {
	return velez_api.NewLokiAPIClient(env.grpcConn)
}

func obsVMAPI(env *TestEnvironment) velez_api.VictoriaMetricsAPIClient {
	return velez_api.NewVictoriaMetricsAPIClient(env.grpcConn)
}

func obsTempoAPI(env *TestEnvironment) velez_api.TempoAPIClient {
	return velez_api.NewTempoAPIClient(env.grpcConn)
}

func obsRequireTaskDone(t *testing.T, env *TestEnvironment, entityID, action string) {
	t.Helper()

	require.NotEmpty(t, entityID)
	require.NotEmpty(t, action)

	task := env.AwaitTask(t, entityID, action)
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(),
		"task %s/%s must reach DONE, error: %s", entityID, action, task.GetError())
}

func awaitObsTaskWithCtx(
	ctx context.Context, env *TestEnvironment, entityID, action string,
) (*velez_api.TaskStatus, error) {
	req := &velez_api.WatchTask_Request{EntityId: entityID, Action: action}

	stream, err := env.TasksApiClient().WatchTask(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "opening WatchTask stream")
	}

	last := &velez_api.TaskStatus{}

	for {
		status, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			return last, nil
		}

		if recvErr != nil {
			return last, rerrors.Wrap(recvErr, "receiving WatchTask status")
		}

		last = status
	}
}

func obsHTTPDo(
	ctx context.Context, httpClient *http.Client, method, rawURL, user, pass string, body []byte, contentType string,
) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "building HTTP request")
	}

	if user != "" {
		req.SetBasicAuth(user, pass)
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "executing HTTP request")
	}

	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "reading HTTP response body")
	}

	return resp.StatusCode, data, nil
}

func obsHTTPGetOK(t *testing.T, httpClient *http.Client, rawURL, user, pass string) []byte {
	t.Helper()

	code, body, err := obsHTTPDo(t.Context(), httpClient, http.MethodGet, rawURL, user, pass, nil, "")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code, "GET %s body: %s", rawURL, string(body))

	return body
}

func obsRequireGrafanaOK(t *testing.T, env *TestEnvironment, grafanaURL, user, pass string) {
	t.Helper()

	httpClient := env.DindHttpClient()

	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		code, body, err := obsHTTPDo(t.Context(), httpClient, http.MethodGet, grafanaURL+"/api/health", user, pass, nil, "")

		require.NoError(collect, err)
		require.Equal(collect, http.StatusOK, code, string(body))
	}, obsServiceReadyWait, obsPollEvery)
}

func obsFindContainersByLabel(
	ctx context.Context, docker client.APIClient, labelFilter string,
) ([]container.Summary, error) {
	args := filters.NewArgs(filters.Arg("label", labelFilter))

	list, err := docker.ContainerList(ctx, container.ListOptions{All: true, Filters: args})
	if err != nil {
		return nil, rerrors.Wrap(err, "listing containers by label "+labelFilter)
	}

	return list, nil
}

func obsInspectServiceContainer(
	ctx context.Context, docker client.APIClient, serviceName string,
) (container.InspectResponse, bool, error) {
	list, err := obsFindContainersByLabel(ctx, docker, labels.VervServiceLabel+"="+serviceName)
	if err != nil {
		return container.InspectResponse{}, false, rerrors.Wrap(err)
	}

	for _, item := range list {
		if item.Labels[labels.PostgresExporterLabel] != "" || item.Labels[labels.AlloyCollectorLabel] != "" {
			continue
		}

		info, insErr := docker.ContainerInspect(ctx, item.ID)
		if insErr != nil {
			return container.InspectResponse{}, false, rerrors.Wrap(insErr, "inspecting service container")
		}

		return info, true, nil
	}

	return container.InspectResponse{}, false, nil
}

func obsRequireRunningContainer(t *testing.T, env *TestEnvironment, serviceName string) container.InspectResponse {
	t.Helper()

	var found container.InspectResponse

	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		info, ok, err := obsInspectServiceContainer(t.Context(), env.DockerClient(), serviceName)

		require.NoError(collect, err)
		require.True(collect, ok, "expected container with VERV_SERVICE=%s", serviceName)
		require.NotNil(collect, info.State)
		require.Equal(collect, obsStateActive, info.State.Status, "container for "+serviceName)

		found = info
	}, obsServiceReadyWait, obsPollEvery)

	return found
}

func obsServiceSignals(t *testing.T, env *TestEnvironment, serviceKey string) *velez_api.ServiceObservability {
	t.Helper()

	req := &velez_api.GetServiceObservability_Request{ServiceKey: serviceKey}
	resp, err := obsObservabilityAPI(env).GetServiceObservability(t.Context(), req)

	require.NoError(t, err)
	require.NotNil(t, resp.GetObservability())

	return resp.GetObservability()
}

func obsListPluginState(t *testing.T, env *TestEnvironment) (velez_api.VervPlugin_State, string, bool) {
	t.Helper()

	req := &velez_api.ListPlugins_Request{}
	resp, err := env.ControlPlaneClient().ListPlugins(t.Context(), req)

	require.NoError(t, err)

	for _, p := range resp.GetPlugins() {
		if p.GetType() == velez_api.VervPluginType_grafana {
			return p.GetState(), p.GetServiceName(), true
		}
	}

	return velez_api.VervPlugin_State(0), "", false
}

func obsLokiQueryValues(serviceName, limit string) url.Values {
	now := time.Now()

	return url.Values{
		obsQueryKey: {`{service="` + serviceName + `"}`},
		obsLimitKey: {limit},
		"direction": {"backward"},
		obsStartKey: {strconv.FormatInt(now.Add(-30*time.Minute).UnixNano(), 10)},
		obsEndKey:   {strconv.FormatInt(now.Add(time.Minute).UnixNano(), 10)},
	}
}

func obsLokiLatestTimestamp(
	ctx context.Context, httpClient *http.Client, lokiBase, serviceName string,
) (int64, bool, error) {
	rawURL := strings.TrimRight(lokiBase, "/") + "/loki/api/v1/query_range?" +
		obsLokiQueryValues(serviceName, "1").Encode()

	code, body, err := obsHTTPDo(ctx, httpClient, http.MethodGet, rawURL, "", "", nil, "")
	if err != nil {
		return 0, false, rerrors.Wrap(err)
	}

	if code != http.StatusOK {
		return 0, false, rerrors.Wrap(errObsUnexpectedStatus, "loki status "+strconv.Itoa(code)+": "+string(body))
	}

	parsed := obsLokiQueryResponse{}

	err = json.Unmarshal(body, &parsed)
	if err != nil {
		return 0, false, rerrors.Wrap(err, "decoding loki query_range response")
	}

	var maxTS int64

	isFound := false

	for _, stream := range parsed.Data.Result {
		for _, pair := range stream.Values {
			if len(pair) < 2 {
				continue
			}

			ts, parseErr := strconv.ParseInt(pair[0], 10, 64)
			if parseErr == nil && (!isFound || ts > maxTS) {
				maxTS = ts
				isFound = true
			}
		}
	}

	return maxTS, isFound, nil
}

func obsLokiHasMarker(
	ctx context.Context, httpClient *http.Client, lokiBase, serviceName, marker string,
) (bool, error) {
	rawURL := strings.TrimRight(lokiBase, "/") + "/loki/api/v1/query_range?" +
		obsLokiQueryValues(serviceName, "200").Encode()

	code, body, err := obsHTTPDo(ctx, httpClient, http.MethodGet, rawURL, "", "", nil, "")
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if code != http.StatusOK {
		return false, rerrors.Wrap(errObsUnexpectedStatus, "loki status "+strconv.Itoa(code))
	}

	parsed := obsLokiQueryResponse{}

	err = json.Unmarshal(body, &parsed)
	if err != nil {
		return false, rerrors.Wrap(err, "decoding loki query_range response")
	}

	for _, stream := range parsed.Data.Result {
		for _, pair := range stream.Values {
			if len(pair) >= 2 && strings.Contains(pair[1], marker) {
				return true, nil
			}
		}
	}

	return false, nil
}

func obsVMHasServiceSeries(
	ctx context.Context, httpClient *http.Client, vmBase, metricName, serviceName string,
) (bool, error) {
	q := url.Values{obsQueryKey: {metricName + `{service="` + serviceName + `"}`}}
	rawURL := strings.TrimRight(vmBase, "/") + "/api/v1/query?" + q.Encode()

	code, body, err := obsHTTPDo(ctx, httpClient, http.MethodGet, rawURL, "", "", nil, "")
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if code != http.StatusOK {
		return false, rerrors.Wrap(errObsUnexpectedStatus, "vm query status "+strconv.Itoa(code))
	}

	parsed := obsVMQueryResponse{}

	err = json.Unmarshal(body, &parsed)
	if err != nil {
		return false, rerrors.Wrap(err, "decoding vm query response")
	}

	for _, series := range parsed.Data.Result {
		if series.Metric["service"] != serviceName || len(series.Value) < 2 {
			continue
		}

		var val string

		err = json.Unmarshal(series.Value[1], &val)
		if err == nil && val == "1" {
			return true, nil
		}
	}

	return false, nil
}

func obsFreshCleanupEnv(t *testing.T, ctx context.Context, env *TestEnvironment) *TestEnvironment {
	t.Helper()

	cleanEnv := &TestEnvironment{
		t:        t,
		Cfg:      env.Cfg,
		velezKey: env.velezKey,
		velez:    env.velez,
	}

	target := net.JoinHostPort(cleanEnv.velez.name, velezContainerPort.Port())
	connectGrpc(t, cleanEnv, "passthrough:///"+target, grpc.WithContextDialer(
		func(dctx context.Context, _ string) (net.Conn, error) {
			return cleanEnv.DindDialContext(dctx, "tcp", target)
		},
	))

	readyDeadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(readyDeadline) {
		callCtx, cancelCall := context.WithTimeout(ctx, 3*time.Second)
		_, err := cleanEnv.VelezApiClient().Version(callCtx, &velez_api.Version_Request{})

		cancelCall()

		if err == nil {
			return cleanEnv
		}

		select {
		case <-ctx.Done():
			return cleanEnv
		case <-time.After(300 * time.Millisecond):
		}
	}

	return cleanEnv
}

func cleanupObservabilityTest(t *testing.T, env *TestEnvironment, plan *obsCleanupPlan) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), obsCleanupTimeout)
	defer cancel()

	cleanEnv := obsFreshCleanupEnv(t, ctx, env)
	obsAPI := obsObservabilityAPI(cleanEnv)

	if plan.pg != "" {
		pgReq := &velez_api.SetPostgresMetricsExporter_Request{PostgresServiceName: plan.pg, Enabled: false}

		pgResp, pgErr := obsAPI.SetPostgresMetricsExporter(ctx, pgReq)
		if pgErr != nil {
			t.Logf("observability cleanup: disabling pg exporter failed: %v", pgErr)
		} else {
			awaitObsCleanupTask(t, ctx, cleanEnv, pgResp.GetEntityId(), pgResp.GetAction())
		}

		pgDropReq := &velez_api.DropPgInstance_Request{Name: plan.pg}

		dropPG, dropErr := cleanEnv.PgaasClient().DropPgInstance(ctx, pgDropReq)
		if dropErr != nil {
			t.Logf("observability cleanup: drop pg %s: %v", plan.pg, dropErr)
		} else {
			awaitObsCleanupTask(t, ctx, cleanEnv, dropPG.GetEntityId(), dropPG.GetAction())
		}
	}

	if plan.graf != "" {
		dropOne := func() (string, string, error) {
			dropReq := &velez_api.DropGrafanaInstance_Request{Name: plan.graf}

			r, dropErr := obsGrafanaAPI(cleanEnv).DropGrafanaInstance(ctx, dropReq)

			return r.GetEntityId(), r.GetAction(), dropErr
		}
		enqueueObsCleanupDrop(t, ctx, cleanEnv, plan.graf, dropOne)
	}

	if plan.loki != "" {
		dropOne := func() (string, string, error) {
			dropReq := &velez_api.DropLokiInstance_Request{Name: plan.loki}

			r, dropErr := obsLokiAPI(cleanEnv).DropLokiInstance(ctx, dropReq)

			return r.GetEntityId(), r.GetAction(), dropErr
		}
		enqueueObsCleanupDrop(t, ctx, cleanEnv, plan.loki, dropOne)
	}

	if plan.vm != "" {
		dropOne := func() (string, string, error) {
			dropReq := &velez_api.DropVictoriaMetricsInstance_Request{Name: plan.vm}

			r, dropErr := obsVMAPI(cleanEnv).DropVictoriaMetricsInstance(ctx, dropReq)

			return r.GetEntityId(), r.GetAction(), dropErr
		}
		enqueueObsCleanupDrop(t, ctx, cleanEnv, plan.vm, dropOne)
	}

	if plan.tempo != "" {
		dropOne := func() (string, string, error) {
			dropReq := &velez_api.DropTempoInstance_Request{Name: plan.tempo}

			r, dropErr := obsTempoAPI(cleanEnv).DropTempoInstance(ctx, dropReq)

			return r.GetEntityId(), r.GetAction(), dropErr
		}
		enqueueObsCleanupDrop(t, ctx, cleanEnv, plan.tempo, dropOne)
	}

	clearReq := &velez_api.UpdateObservabilityConfig_Request{
		Config: &velez_api.ObservabilityConfig{
			LogScrape: &velez_api.LogScrapePolicy{ScrapeByDefault: proto.Bool(true)},
		},
	}

	clearResp, clearErr := obsAPI.UpdateObservabilityConfig(ctx, clearReq)
	if clearErr != nil {
		t.Logf("observability cleanup: clearing config links failed: %v", clearErr)
	} else {
		awaitObsCleanupTask(t, ctx, cleanEnv, clearResp.GetEntityId(), clearResp.GetAction())
	}

	sweepObsDockerLeftovers(t, cleanEnv, plan)
}

func enqueueObsCleanupDrop(
	t *testing.T, ctx context.Context, env *TestEnvironment, label string, enqueue func() (string, string, error),
) {
	t.Helper()

	entityID, action, dropErr := enqueue()
	if dropErr != nil {
		t.Logf("observability cleanup: drop %s failed: %v", label, dropErr)

		return
	}

	awaitObsCleanupTask(t, ctx, env, entityID, action)
}

func awaitObsCleanupTask(t *testing.T, ctx context.Context, env *TestEnvironment, entityID, action string) {
	t.Helper()

	if entityID == "" || action == "" {
		return
	}

	taskCtx, cancel := context.WithTimeout(ctx, obsCleanupTaskWait)
	defer cancel()

	final, err := awaitObsTaskWithCtx(taskCtx, env, entityID, action)
	if err != nil {
		t.Logf("observability cleanup: awaiting %s/%s: %v", entityID, action, err)

		return
	}

	if final.GetStatus() != velez_api.TaskStatus_DONE {
		t.Logf("observability cleanup: task %s/%s ended with %s (%s)", entityID, action, final.GetStatus(), final.GetError())
	}
}

func sweepObsDockerLeftovers(t *testing.T, env *TestEnvironment, plan *obsCleanupPlan) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), obsCleanupTaskWait)
	defer cancel()

	docker := env.DockerClient()

	removeManagedByFilter := func(labelFilter string) {
		list, err := obsFindContainersByLabel(ctx, docker, labelFilter)
		if err != nil {
			t.Logf("observability cleanup: list %s: %v", labelFilter, err)

			return
		}

		for _, item := range list {
			isManaged := item.Labels[labels.PostgresExporterLabel] != "" ||
				item.Labels[labels.AlloyCollectorLabel] != "" || item.Labels[obsCadvisorLabel] != ""
			if !isManaged {
				continue
			}

			remErr := docker.ContainerRemove(ctx, item.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
			if remErr != nil {
				t.Logf("observability cleanup: remove container %s: %v", item.ID, remErr)
			}
		}
	}

	removeManagedByFilter(labels.AlloyCollectorLabel)
	removeManagedByFilter(obsCadvisorLabel)
	removeManagedByFilter(labels.PostgresExporterLabel)

	// Named volumes survive docker rm -v: drop Alloy's data volume so the next test's fresh VM
	// does not inherit queued remote-write WAL samples from earlier tests' collectors.
	volErr := docker.VolumeRemove(ctx, obsAlloyDataVolume, true)
	if volErr != nil {
		t.Logf("observability cleanup: remove Alloy data volume: %v", volErr)
	}

	services := make([]string, 0, len(plan.services)+4)

	services = append(services, plan.services...)

	for _, svc := range []string{plan.graf, plan.loki, plan.vm, plan.tempo} {
		if svc != "" {
			services = append(services, svc)
		}
	}

	for _, svc := range services {
		list, err := obsFindContainersByLabel(ctx, docker, labels.VervServiceLabel+"="+svc)
		if err == nil {
			for _, item := range list {
				_ = docker.ContainerRemove(ctx, item.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
			}
		}

		_ = docker.ContainerRemove(ctx, svc, container.RemoveOptions{Force: true, RemoveVolumes: true})
	}
}

func Test_ObservabilityGrafanaStackAPI(t *testing.T) {
	env := NewEnvironment(t)
	ctx := t.Context()

	bare := "o" + obsHexSuffix(t)
	grafFull := labels.GrafanaNamePrefix + bare
	lokiFull := labels.LokiNamePrefix + bare
	vmFull := labels.VictoriaMetricsNamePrefix + bare
	tempoFull := labels.TempoNamePrefix + bare

	plan := &obsCleanupPlan{
		graf: grafFull, loki: lokiFull, vm: vmFull, tempo: tempoFull,
		services: []string{grafFull, lokiFull, vmFull, tempoFull},
	}

	t.Cleanup(func() { cleanupObservabilityTest(t, env, plan) })

	grafanaClient := obsGrafanaAPI(env)
	createReq := &velez_api.CreateGrafanaInstance_Request{
		Name:                   bare,
		IncludeLoki:            proto.Bool(true),
		IncludeVictoriaMetrics: proto.Bool(true),
		IncludeTempo:           proto.Bool(true),
		IncludeAlloy:           proto.Bool(true),
	}

	createResp, err := grafanaClient.CreateGrafanaInstance(ctx, createReq)
	require.NoError(t, err)
	require.Equal(t, grafFull, createResp.GetEntityId())
	require.Equal(t, jobs.CreateGrafanaInstanceAction, createResp.GetAction())

	obsRequireTaskDone(t, env, createResp.GetEntityId(), createResp.GetAction())
	obsRequireTaskDone(t, env, obsApplyEntityID, jobs.ApplyObservabilityConfigAction)

	obsAssertStackInstancesListed(t, env, bare)

	grafContainer := obsRequireRunningContainer(t, env, grafFull)
	require.Equal(t, obsStateActive, grafContainer.State.Status)
	obsRequireRunningContainer(t, env, lokiFull)
	obsRequireRunningContainer(t, env, vmFull)
	obsRequireRunningContainer(t, env, tempoFull)

	credsReq := &velez_api.GetGrafanaInstanceCredentials_Request{Name: grafFull}
	creds, err := grafanaClient.GetGrafanaInstanceCredentials(ctx, credsReq)
	require.NoError(t, err)
	require.Equal(t, domain.GrafanaDefaultAdminUser, creds.GetAdminUsername())
	require.NotEmpty(t, creds.GetAdminPassword())
	require.True(t, strings.HasPrefix(creds.GetInternalEndpoint(), "http://"), creds.GetInternalEndpoint())
	require.NotEmpty(t, creds.GetBrowserUrl())

	grafInternal := strings.TrimRight(creds.GetInternalEndpoint(), "/")
	obsRequireGrafanaOK(t, env, grafInternal, creds.GetAdminUsername(), creds.GetAdminPassword())
	obsRequireBrowserURLReachable(t, env, creds.GetBrowserUrl())

	obsAssertGrafanaProvisionedContent(t, env, grafInternal, creds.GetAdminUsername(), creds.GetAdminPassword())

	obsAPI := obsObservabilityAPI(env)
	cfgReq := &velez_api.GetObservabilityConfig_Request{}
	cfgResp, err := obsAPI.GetObservabilityConfig(ctx, cfgReq)
	require.NoError(t, err)

	cfg := cfgResp.GetConfig()
	require.Equal(t, domain.ToolLinkSourceInstance, cfg.GetGrafanaLink().GetSource())
	require.Equal(t, grafFull, cfg.GetGrafanaLink().GetServiceName())
	require.Equal(t, lokiFull, cfg.GetLogsLink().GetServiceName())
	require.Equal(t, vmFull, cfg.GetMetricsLink().GetServiceName())
	require.Equal(t, tempoFull, cfg.GetTracesLink().GetServiceName())

	pluginState, pluginSvc, foundPlugin := obsListPluginState(t, env)
	require.True(t, foundPlugin, "grafana plugin must be listed when linked")
	require.Equal(t, velez_api.VervPlugin_running, pluginState)
	require.Equal(t, grafFull, pluginSvc)

	pingReq := &velez_api.PingObservabilityTarget_Request{
		Url:  creds.GetInternalEndpoint(),
		Kind: domain.ObservabilityEngineGrafana,
	}
	pingResp, err := obsAPI.PingObservabilityTarget(ctx, pingReq)

	require.NoError(t, err)
	require.True(t, pingResp.GetOk(), "PingObservabilityTarget failed: %s", pingResp.GetMessage())
	require.Contains(t, pingResp.GetCheckedUrl(), "/api/health")
}

func obsAssertStackInstancesListed(t *testing.T, env *TestEnvironment, bare string) {
	t.Helper()

	ctx := t.Context()
	grafFull := labels.GrafanaNamePrefix + bare
	lokiFull := labels.LokiNamePrefix + bare
	vmFull := labels.VictoriaMetricsNamePrefix + bare
	tempoFull := labels.TempoNamePrefix + bare

	grafList, err := obsGrafanaAPI(env).ListGrafanaInstances(ctx, &velez_api.ListGrafanaInstances_Request{})
	require.NoError(t, err)

	grafInst := findGrafByName(grafList.GetInstances(), grafFull)
	require.NotNil(t, grafInst, "created Grafana instance must appear in ListGrafanaInstances")
	require.Equal(t, grafFull, grafInst.GetServiceName())
	require.Equal(t, bare, grafInst.GetDisplayName())
	require.Equal(t, obsStateActive, grafInst.GetStatus())
	require.NotNil(t, grafInst.ExposedPort)
	require.NotEmpty(t, grafInst.GetBrowserUrl())

	lokiInst := findLokiByName(listLoki(t, env, ctx), lokiFull)
	require.NotNil(t, lokiInst)
	require.Equal(t, bare, lokiInst.GetDisplayName())
	require.Equal(t, lokiFull, lokiInst.GetServiceName())

	vmInst := findVMByName(listVM(t, env, ctx), vmFull)
	require.NotNil(t, vmInst)
	require.Equal(t, bare, vmInst.GetDisplayName())

	tempoInst := findTempoByName(listTempo(t, env, ctx), tempoFull)
	require.NotNil(t, tempoInst)
	require.Equal(t, bare, tempoInst.GetDisplayName())

	credsReq := &velez_api.GetGrafanaInstanceCredentials_Request{Name: grafFull}
	creds, err := obsGrafanaAPI(env).GetGrafanaInstanceCredentials(ctx, credsReq)
	require.NoError(t, err)

	instJSON, err := protojson.Marshal(grafInst)
	require.NoError(t, err)
	require.NotContains(t, string(instJSON), creds.GetAdminPassword(), "instance list must not leak admin password")
}

func listLoki(t *testing.T, env *TestEnvironment, ctx context.Context) []*velez_api.LokiInstance {
	t.Helper()

	resp, err := obsLokiAPI(env).ListLokiInstances(ctx, &velez_api.ListLokiInstances_Request{})
	require.NoError(t, err)

	return resp.GetInstances()
}

func listVM(t *testing.T, env *TestEnvironment, ctx context.Context) []*velez_api.VictoriaMetricsInstance {
	t.Helper()

	resp, err := obsVMAPI(env).ListVictoriaMetricsInstances(ctx, &velez_api.ListVictoriaMetricsInstances_Request{})
	require.NoError(t, err)

	return resp.GetInstances()
}

func listTempo(t *testing.T, env *TestEnvironment, ctx context.Context) []*velez_api.TempoInstance {
	t.Helper()

	resp, err := obsTempoAPI(env).ListTempoInstances(ctx, &velez_api.ListTempoInstances_Request{})
	require.NoError(t, err)

	return resp.GetInstances()
}

func findGrafByName(items []*velez_api.GrafanaInstance, name string) *velez_api.GrafanaInstance {
	for _, item := range items {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func findLokiByName(items []*velez_api.LokiInstance, name string) *velez_api.LokiInstance {
	for _, item := range items {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func findVMByName(items []*velez_api.VictoriaMetricsInstance, name string) *velez_api.VictoriaMetricsInstance {
	for _, item := range items {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func findTempoByName(items []*velez_api.TempoInstance, name string) *velez_api.TempoInstance {
	for _, item := range items {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func obsRequireBrowserURLReachable(t *testing.T, env *TestEnvironment, browserURL string) {
	t.Helper()

	parsed, err := url.Parse(browserURL)
	require.NoError(t, err)
	require.NotEmpty(t, parsed.Port(), "Grafana BrowserUrl must carry published port: %s", browserURL)

	portNum, err := strconv.Atoi(parsed.Port())
	require.NoError(t, err)
	require.Positive(t, portNum)

	healthURL := "http://" + dindGatewayAddr(t, portNum) + "/api/health"
	code, _, err := obsHTTPDo(t.Context(), env.DindHttpClient(), http.MethodGet, healthURL, "", "", nil, "")

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code, "Grafana published BrowserUrl port must serve /api/health")
}

func obsAssertGrafanaProvisionedContent(t *testing.T, env *TestEnvironment, grafInternal, user, pass string) {
	t.Helper()

	httpClient := env.DindHttpClient()

	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		code, body, err := obsHTTPDo(
			t.Context(), httpClient, http.MethodGet, grafInternal+"/api/datasources", user, pass, nil, "",
		)

		require.NoError(collect, err)
		require.Equal(collect, http.StatusOK, code)

		datasources := make([]obsGrafanaDatasource, 0)

		require.NoError(collect, json.Unmarshal(body, &datasources))

		byUID := make(map[string]obsGrafanaDatasource, len(datasources))
		for _, ds := range datasources {
			byUID[ds.UID] = ds
		}

		require.Contains(collect, byUID, "loki")
		require.Contains(collect, byUID, "victoriametrics")
		require.Contains(collect, byUID, "tempo")
	}, obsServiceReadyWait, obsPollEvery)

	code, dsBody, err := obsHTTPDo(
		t.Context(), httpClient, http.MethodGet, grafInternal+"/api/datasources", user, pass, nil, "",
	)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, code)

	datasources := make([]obsGrafanaDatasource, 0)
	require.NoError(t, json.Unmarshal(dsBody, &datasources))

	byUID := make(map[string]obsGrafanaDatasource, len(datasources))
	for _, ds := range datasources {
		byUID[ds.UID] = ds
	}

	require.Equal(t, "prometheus", byUID["victoriametrics"].Type)
	require.Equal(t, "loki", byUID["loki"].Type)
	require.Equal(t, "tempo", byUID["tempo"].Type)

	serviceDashBody := obsHTTPGetOK(
		t, httpClient, grafInternal+"/api/dashboards/uid/velez-service-overview", user, pass,
	)
	serviceDash := obsGrafanaDashboard{}
	require.NoError(t, json.Unmarshal(serviceDashBody, &serviceDash))
	require.Equal(t, "Velez Service Overview", serviceDash.Dashboard.Title)

	pgDashBody := obsHTTPGetOK(
		t, httpClient, grafInternal+"/api/dashboards/uid/velez-postgres", user, pass,
	)
	pgDash := obsGrafanaDashboard{}
	require.NoError(t, json.Unmarshal(pgDashBody, &pgDash))
	require.Equal(t, "Velez PostgreSQL", pgDash.Dashboard.Title)
}

func Test_ObservabilityLinksScrapeAndTiles(t *testing.T) {
	env := NewEnvironment(t)

	bare := "o" + obsHexSuffix(t)
	suffix := obsHexSuffix(t)
	sub := obsTileSubjects{
		grafFull:  labels.GrafanaNamePrefix + bare,
		lokiFull:  labels.LokiNamePrefix + bare,
		vmFull:    labels.VictoriaMetricsNamePrefix + bare,
		tempoFull: labels.TempoNamePrefix + bare,
		svcA:      "obsloga" + suffix,
		svcB:      "obslogb" + suffix,
		svcEnv:    "obsenv" + suffix,
		svcMtr:    "obsmtr" + suffix,
		svcVerv:   "obsverv" + suffix,
		markerA:   "markera" + suffix,
		markerB:   "markerb" + suffix,
	}

	plan := &obsCleanupPlan{
		graf: sub.grafFull, loki: sub.lokiFull, vm: sub.vmFull, tempo: sub.tempoFull,
		services: []string{sub.svcA, sub.svcB, sub.svcEnv, sub.svcMtr, sub.svcVerv},
	}

	t.Cleanup(func() { cleanupObservabilityTest(t, env, plan) })

	obsCreateAndLinkStackForTiles(t, env, sub.grafFull, bare)

	// Restart Velez in place: links, templates and scrape policy must survive a real process restart.
	env = restartedContainerEnvironment(t, env)
	obsAssertLinksSurvivedRestart(t, env, sub)

	obsCreateTileWorkloads(t, env, sub)
	obsAssertTileSignalMatrix(t, env, sub)
	obsAssertLogScrapePolicyCycle(t, env, sub)
	obsAssertMetricsScrapeCycle(t, env, sub)
	obsAssertRealOTLPTraceIngestion(t, env, env.DindHttpClient(), sub.tempoFull, sub.svcVerv)
}

func obsCreateAndLinkStackForTiles(t *testing.T, env *TestEnvironment, grafFull, bare string) {
	t.Helper()

	ctx := t.Context()
	obsAPI := obsObservabilityAPI(env)

	createReq := &velez_api.CreateGrafanaInstance_Request{
		Name:                   bare,
		IncludeLoki:            proto.Bool(true),
		IncludeVictoriaMetrics: proto.Bool(true),
		IncludeTempo:           proto.Bool(true),
		IncludeAlloy:           proto.Bool(true),
	}

	createResp, err := obsGrafanaAPI(env).CreateGrafanaInstance(ctx, createReq)
	require.NoError(t, err)
	obsRequireTaskDone(t, env, createResp.GetEntityId(), createResp.GetAction())
	obsRequireTaskDone(t, env, obsApplyEntityID, jobs.ApplyObservabilityConfigAction)

	pluginState, pluginSvc, foundPlugin := obsListPluginState(t, env)
	require.True(t, foundPlugin)
	require.Equal(t, velez_api.VervPlugin_running, pluginState)
	require.Equal(t, grafFull, pluginSvc)

	cfgReq := &velez_api.GetObservabilityConfig_Request{}
	cfgResp, err := obsAPI.GetObservabilityConfig(ctx, cfgReq)
	require.NoError(t, err)

	customCfg := cfgResp.GetConfig()
	mt := customCfg.GetMetricsTemplates()
	lt := customCfg.GetLogsTemplates()

	require.NotNil(t, mt)
	require.NotNil(t, lt)

	mt.DefaultUrl = obsMetricsTemplate
	lt.DefaultUrl = obsLogsTemplate
	customCfg.LogScrape = &velez_api.LogScrapePolicy{ScrapeByDefault: proto.Bool(true)}

	updReq := &velez_api.UpdateObservabilityConfig_Request{Config: customCfg}
	updResp, err := obsAPI.UpdateObservabilityConfig(ctx, updReq)
	require.NoError(t, err)
	require.Equal(t, obsApplyEntityID, updResp.GetEntityId())
	require.Equal(t, jobs.ApplyObservabilityConfigAction, updResp.GetAction())

	obsRequireTaskDone(t, env, updResp.GetEntityId(), updResp.GetAction())
}

func obsAssertLinksSurvivedRestart(t *testing.T, env *TestEnvironment, sub obsTileSubjects) {
	t.Helper()

	ctx := t.Context()
	obsAPI := obsObservabilityAPI(env)

	cfgReq := &velez_api.GetObservabilityConfig_Request{}
	persistedResp, err := obsAPI.GetObservabilityConfig(ctx, cfgReq)
	require.NoError(t, err)

	persisted := persistedResp.GetConfig()
	require.Equal(t, sub.grafFull, persisted.GetGrafanaLink().GetServiceName())
	require.Equal(t, sub.lokiFull, persisted.GetLogsLink().GetServiceName())
	require.Equal(t, sub.vmFull, persisted.GetMetricsLink().GetServiceName())
	require.Equal(t, sub.tempoFull, persisted.GetTracesLink().GetServiceName())
	require.Equal(t, obsMetricsTemplate, persisted.GetMetricsTemplates().GetDefaultUrl())
	require.Equal(t, obsLogsTemplate, persisted.GetLogsTemplates().GetDefaultUrl())
	require.True(t, persisted.GetLogScrape().GetScrapeByDefault())

	grafCredsReq := &velez_api.GetGrafanaInstanceCredentials_Request{Name: sub.grafFull}
	grafCreds, err := obsGrafanaAPI(env).GetGrafanaInstanceCredentials(ctx, grafCredsReq)
	require.NoError(t, err)
	require.NotEmpty(t, grafCreds.GetAdminPassword())

	pluginState, pluginSvc, foundPlugin := obsListPluginState(t, env)
	require.True(t, foundPlugin)
	require.Equal(t, velez_api.VervPlugin_running, pluginState)
	require.Equal(t, sub.grafFull, pluginSvc)
}

func obsCreateTileWorkloads(t *testing.T, env *TestEnvironment, sub obsTileSubjects) {
	t.Helper()

	obsCreateLogWorkload(t, env, sub.svcA, sub.markerA)
	obsCreateLogWorkload(t, env, sub.svcB, sub.markerB)
	obsCreateEnvOnlyOTelWorkload(t, env, sub.svcEnv)

	metricsTargetReq := &velez_api.CreateSmerd_Request{
		Name:         sub.svcMtr,
		ImageName:    obsVMImage,
		Environment:  environments.DefaultEnvironmentName,
		IgnoreConfig: true,
		Labels:       map[string]string{labels.VervServiceLabel: sub.svcMtr},
		Settings: &velez_api.Container_Settings{
			Network: []*velez_api.NetworkBind{{NetworkName: clusterenv.VervNetwork}},
		},
	}

	_ = env.CreateSmerd(t, metricsTargetReq)
	obsRequireRunningContainer(t, env, sub.svcMtr)

	obsDeployVervObservabilityService(t, env, sub.svcVerv)

	vervContainer := obsRequireRunningContainer(t, env, sub.svcVerv)
	require.Equal(t, "4317", vervContainer.Config.Labels[labels.OtelPortLabel])
	require.Equal(t, "8428", vervContainer.Config.Labels[labels.MetricsPortLabel])
}

func obsAssertTileSignalMatrix(t *testing.T, env *TestEnvironment, sub obsTileSubjects) {
	t.Helper()

	soA := obsServiceSignals(t, env, sub.svcA)
	require.Equal(t, obsSignalUnlocked, soA.GetLogs().GetState())
	require.True(t, soA.GetLogs().GetScrapingEnabled())
	require.Contains(t, soA.GetLogs().GetTooltip(), "Log collection")
	require.Contains(t, soA.GetLogs().GetUrl(), sub.svcA)
	require.Contains(t, soA.GetLogs().GetUrl(), obsDropMarker)
	require.Equal(t, obsSignalDisabled, soA.GetMetrics().GetState())
	require.Contains(t, strings.ToLower(soA.GetMetrics().GetTooltip()), "metrics port")
	require.Equal(t, obsSignalDisabled, soA.GetTraces().GetState())

	soEnv := obsServiceSignals(t, env, sub.svcEnv)
	require.Equal(t, obsSignalDisabled, soEnv.GetTraces().GetState())
	require.Contains(t, soEnv.GetTraces().GetTooltip(), "otel_port")

	soMtrBefore := obsServiceSignals(t, env, sub.svcMtr)
	require.Equal(t, obsSignalDisabled, soMtrBefore.GetMetrics().GetState())

	soVerv := obsServiceSignals(t, env, sub.svcVerv)
	require.Equal(t, obsSignalUnlocked, soVerv.GetTraces().GetState())
	require.NotEmpty(t, soVerv.GetTraces().GetUrl())
	require.Contains(t, soVerv.GetTraces().GetUrl(), sub.svcVerv)
	require.Equal(t, obsSignalUnlocked, soVerv.GetMetrics().GetState())
	require.Equal(t, uint32(domain.VictoriaMetricsDefaultPort), soVerv.GetMetricsPort())
}

func obsAssertLogScrapePolicyCycle(t *testing.T, env *TestEnvironment, sub obsTileSubjects) {
	t.Helper()

	ctx := t.Context()
	httpClient := env.DindHttpClient()
	obsAPI := obsObservabilityAPI(env)

	lokiCredsReq := &velez_api.GetLokiInstanceCredentials_Request{Name: sub.lokiFull}
	lokiCreds, err := obsLokiAPI(env).GetLokiInstanceCredentials(ctx, lokiCredsReq)
	require.NoError(t, err)

	lokiBase := lokiCreds.GetInternalEndpoint()

	require.Eventually(t, func() bool {
		okA, errA := obsLokiHasMarker(ctx, httpClient, lokiBase, sub.svcA, sub.markerA)
		okB, errB := obsLokiHasMarker(ctx, httpClient, lokiBase, sub.svcB, sub.markerB)

		return errA == nil && errB == nil && okA && okB
	}, obsScrapeWait, obsPollEvery, "Loki must contain log lines from both svcA and svcB")

	grafCredsReq := &velez_api.GetGrafanaInstanceCredentials_Request{Name: sub.grafFull}
	grafCreds, err := obsGrafanaAPI(env).GetGrafanaInstanceCredentials(ctx, grafCredsReq)
	require.NoError(t, err)

	proxyQuery := url.Values{obsQueryKey: {`{service="` + sub.svcA + `"}`}, obsLimitKey: {"5"}}
	proxyURL := strings.TrimRight(grafCreds.GetInternalEndpoint(), "/") +
		"/api/datasources/proxy/uid/loki/loki/api/v1/query_range?" + proxyQuery.Encode()

	_ = obsHTTPGetOK(t, httpClient, proxyURL, grafCreds.GetAdminUsername(), grafCreds.GetAdminPassword())

	idABefore := obsRequireRunningContainer(t, env, sub.svcA).ID
	disableLogsReq := &velez_api.UpdateServiceObservability_Request{
		ServiceKey:       sub.svcA,
		LogScrapeEnabled: proto.Bool(false),
	}

	disableLogsResp, err := obsAPI.UpdateServiceObservability(ctx, disableLogsReq)
	require.NoError(t, err)
	require.False(t, disableLogsResp.GetObservability().GetLogs().GetScrapingEnabled())
	require.Equal(t, obsSignalDisabled, disableLogsResp.GetObservability().GetLogs().GetState())
	obsRequireTaskDone(t, env, obsApplyEntityID, jobs.ApplyObservabilityConfigAction)

	infoAAfter := obsRequireRunningContainer(t, env, sub.svcA)
	require.Equal(t, idABefore, infoAAfter.ID, "disabling log scrape must not recreate service container")

	require.Eventually(t, func() bool {
		tsA, ok, tsErr := obsLokiLatestTimestamp(ctx, httpClient, lokiBase, sub.svcA)

		return tsErr == nil && ok && time.Now().Add(-obsLogRecentWindow).UnixNano() > tsA
	}, obsScrapeWait, obsPollEvery, "svcA logs must stop arriving after log_scrape_enabled=false")

	tsA1, okA1, err := obsLokiLatestTimestamp(ctx, httpClient, lokiBase, sub.svcA)
	require.NoError(t, err)
	require.True(t, okA1)

	tsB1, okB1, err := obsLokiLatestTimestamp(ctx, httpClient, lokiBase, sub.svcB)
	require.NoError(t, err)
	require.True(t, okB1)

	startedStallCheck := time.Now()

	require.Eventually(t, func() bool {
		if time.Since(startedStallCheck) < obsStallWindow {
			return false
		}

		tsA2, okA2, errA := obsLokiLatestTimestamp(ctx, httpClient, lokiBase, sub.svcA)
		tsB2, okB2, errB := obsLokiLatestTimestamp(ctx, httpClient, lokiBase, sub.svcB)

		return errA == nil && errB == nil && okA2 && okB2 && tsA2 == tsA1 && tsB2 > tsB1
	}, 45*time.Second, time.Second, "svcA logs must stay stalled while svcB logs keep increasing")

	enableLogsReq := &velez_api.UpdateServiceObservability_Request{
		ServiceKey:       sub.svcA,
		LogScrapeEnabled: proto.Bool(true),
	}

	enableLogsResp, err := obsAPI.UpdateServiceObservability(ctx, enableLogsReq)
	require.NoError(t, err)
	require.True(t, enableLogsResp.GetObservability().GetLogs().GetScrapingEnabled())
	obsRequireTaskDone(t, env, obsApplyEntityID, jobs.ApplyObservabilityConfigAction)

	require.Eventually(t, func() bool {
		latestA, okA, tsErr := obsLokiLatestTimestamp(ctx, httpClient, lokiBase, sub.svcA)

		return tsErr == nil && okA && latestA > tsA1
	}, obsScrapeWait, obsPollEvery, "svcA logs must resume after log_scrape_enabled=true")
	require.True(t, obsServiceSignals(t, env, sub.svcA).GetLogs().GetScrapingEnabled())
}

func obsAssertMetricsScrapeCycle(t *testing.T, env *TestEnvironment, sub obsTileSubjects) {
	t.Helper()

	ctx := t.Context()
	httpClient := env.DindHttpClient()
	obsAPI := obsObservabilityAPI(env)

	enableMtrReq := &velez_api.UpdateServiceObservability_Request{
		ServiceKey:         sub.svcMtr,
		MetricsPortEnabled: proto.Bool(true),
		MetricsPort:        proto.Uint32(domain.VictoriaMetricsDefaultPort),
		MetricsPath:        proto.String("/metrics"),
	}

	enableMtrResp, err := obsAPI.UpdateServiceObservability(ctx, enableMtrReq)
	require.NoError(t, err)
	require.Equal(t, obsSignalUnlocked, enableMtrResp.GetObservability().GetMetrics().GetState())
	require.Equal(t, uint32(domain.VictoriaMetricsDefaultPort), enableMtrResp.GetObservability().GetMetricsPort())

	require.Equal(t, jobs.ApplyObservabilityConfigAction, enableMtrResp.GetAction())
	require.NotEmpty(t, enableMtrResp.GetEntityId())
	obsRequireTaskDone(t, env, enableMtrResp.GetEntityId(), enableMtrResp.GetAction())

	vmCredsReq := &velez_api.GetVictoriaMetricsInstanceCredentials_Request{Name: sub.vmFull}
	vmCreds, err := obsVMAPI(env).GetVictoriaMetricsInstanceCredentials(ctx, vmCredsReq)
	require.NoError(t, err)

	vmBase := vmCreds.GetInternalEndpoint()

	require.Eventually(t, func() bool {
		ok, qErr := obsVMHasServiceSeries(ctx, httpClient, vmBase, "up", sub.svcMtr)

		return qErr == nil && ok
	}, obsScrapeWait, obsScrapeTick, "VictoriaMetrics must scrape up=1 for override-enabled service with service label")

	require.Eventually(t, func() bool {
		ok, qErr := obsVMHasServiceSeries(ctx, httpClient, vmBase, "up", sub.svcVerv)

		return qErr == nil && ok
	}, obsScrapeWait, obsScrapeTick, "VictoriaMetrics must scrape up=1 for .verv metrics: true service")
}

func Test_ObservabilityPostgresExporterAPI(t *testing.T) {
	env := NewEnvironment(t)

	bare := "o" + obsHexSuffix(t)
	pgBare := "pg" + obsHexSuffix(t)
	grafFull := labels.GrafanaNamePrefix + bare
	vmFull := labels.VictoriaMetricsNamePrefix + bare
	pgFull := labels.PgaasNamePrefix + pgBare

	plan := &obsCleanupPlan{
		graf: grafFull, vm: vmFull, pg: pgFull,
		services: []string{pgFull},
	}

	t.Cleanup(func() { cleanupObservabilityTest(t, env, plan) })

	obsSetupGrafanaAndVMLinks(t, env, grafFull, vmFull, bare)

	ctx := t.Context()
	obsAPI := obsObservabilityAPI(env)
	httpClient := env.DindHttpClient()

	pgPub := true
	pgCreateReq := &velez_api.CreatePgInstance_Request{Name: pgBare, IsPortPublished: &pgPub}
	pgCreateResp, err := env.PgaasClient().CreatePgInstance(ctx, pgCreateReq)
	require.NoError(t, err)
	obsRequireTaskDone(t, env, pgCreateResp.GetEntityId(), pgCreateResp.GetAction())

	pgBefore := obsFindPgInstance(t, env, pgFull)
	require.Equal(t, uint32(obsPgContainerPort), pgBefore.GetPort())
	require.NotNil(t, pgBefore.ExposedPort)
	require.NotZero(t, pgBefore.GetExposedPort())
	require.Equal(t, obsStateActive, pgBefore.GetStatus())

	pgCredsReq := &velez_api.GetPgInstanceCredentials_Request{Name: pgFull}
	pgCredsBefore, err := env.PgaasClient().GetPgInstanceCredentials(ctx, pgCredsReq)
	require.NoError(t, err)
	require.NotEmpty(t, pgCredsBefore.GetPassword())
	require.NotEmpty(t, pgCredsBefore.GetInNetwork().GetDsn())

	pgDB := openPostgresViaDind(t, pgCredsBefore.GetInNetwork().GetDsn(), env.DindDialContext)
	require.NoError(t, pgDB.PingContext(ctx))

	pgContainerID := obsRequireRunningContainer(t, env, pgFull).ID

	expOnReq := &velez_api.SetPostgresMetricsExporter_Request{PostgresServiceName: pgFull, Enabled: true}
	expOnResp, err := obsAPI.SetPostgresMetricsExporter(ctx, expOnReq)
	require.NoError(t, err)
	require.Equal(t, jobs.SetPgMetricsExporterAction, expOnResp.GetAction())
	obsRequireTaskDone(t, env, expOnResp.GetEntityId(), expOnResp.GetAction())

	obsRequireExporterCount(t, env, pgFull, 1)

	pgAfterEnable := obsFindPgInstance(t, env, pgFull)
	require.Equal(t, pgBefore.GetPort(), pgAfterEnable.GetPort(), "PG container port must not change with exporter")
	require.Equal(t, pgBefore.GetExposedPort(), pgAfterEnable.GetExposedPort(), "PG host port must not change")
	require.Equal(t, pgBefore.GetDbName(), pgAfterEnable.GetDbName())
	require.Equal(t, pgBefore.GetUsername(), pgAfterEnable.GetUsername())
	require.Equal(t, pgBefore.GetStatus(), pgAfterEnable.GetStatus())

	pgCredsAfterEnable, err := env.PgaasClient().GetPgInstanceCredentials(ctx, pgCredsReq)
	require.NoError(t, err)
	require.Equal(t, pgCredsBefore.GetPassword(), pgCredsAfterEnable.GetPassword())
	require.Equal(t, pgCredsBefore.GetInNetwork().GetDsn(), pgCredsAfterEnable.GetInNetwork().GetDsn())
	require.NoError(t, pgDB.PingContext(ctx))
	require.Equal(t, pgContainerID, obsRequireRunningContainer(t, env, pgFull).ID)

	soPG := obsServiceSignals(t, env, pgFull)
	require.Equal(t, uint32(domain.PostgresExporterPort), soPG.GetMetricsPort())
	require.Equal(t, obsSignalUnlocked, soPG.GetMetrics().GetState(), "PG metrics tile must unlock once exporter enabled")

	vmCredsReq := &velez_api.GetVictoriaMetricsInstanceCredentials_Request{Name: vmFull}
	vmCreds, err := obsVMAPI(env).GetVictoriaMetricsInstanceCredentials(ctx, vmCredsReq)
	require.NoError(t, err)

	vmBase := vmCreds.GetInternalEndpoint()

	if ok := assert.Eventually(t, func() bool {
		ok, qErr := obsVMHasPGUpSeries(ctx, httpClient, vmBase, pgFull)

		return qErr == nil && ok
	}, obsPGScrapeWait, obsScrapeTick); !ok {
		obsDumpPGMetricsDiagnostics(t, env, pgFull, vmBase)
		require.FailNow(t, "pg_up must be stored in VM with service label "+pgFull)
	}

	expOffReq := &velez_api.SetPostgresMetricsExporter_Request{PostgresServiceName: pgFull, Enabled: false}
	expOffResp, err := obsAPI.SetPostgresMetricsExporter(ctx, expOffReq)
	require.NoError(t, err)
	obsRequireTaskDone(t, env, expOffResp.GetEntityId(), expOffResp.GetAction())

	obsRequireExporterCount(t, env, pgFull, 0)
	require.Equal(t, pgContainerID, obsRequireRunningContainer(t, env, pgFull).ID)

	pgAfterDisable := obsFindPgInstance(t, env, pgFull)
	require.Equal(t, pgBefore.GetExposedPort(), pgAfterDisable.GetExposedPort())
	require.Equal(t, obsSignalDisabled, obsServiceSignals(t, env, pgFull).GetMetrics().GetState())
}

func obsSetupGrafanaAndVMLinks(t *testing.T, env *TestEnvironment, grafFull, vmFull, bare string) {
	t.Helper()

	ctx := t.Context()
	obsAPI := obsObservabilityAPI(env)

	vmPub := false
	vmCreateReq := &velez_api.CreateVictoriaMetricsInstance_Request{Name: bare, IsPortPublished: &vmPub}
	vmCreateResp, err := obsVMAPI(env).CreateVictoriaMetricsInstance(ctx, vmCreateReq)
	require.NoError(t, err)
	obsRequireTaskDone(t, env, vmCreateResp.GetEntityId(), vmCreateResp.GetAction())

	grafPub := true
	grafCreateReq := &velez_api.CreateGrafanaInstance_Request{
		Name:            bare,
		IsPortPublished: &grafPub,
		IncludeAlloy:    proto.Bool(true),
	}

	grafCreateResp, err := obsGrafanaAPI(env).CreateGrafanaInstance(ctx, grafCreateReq)
	require.NoError(t, err)
	obsRequireTaskDone(t, env, grafCreateResp.GetEntityId(), grafCreateResp.GetAction())
	obsRequireTaskDone(t, env, obsApplyEntityID, jobs.ApplyObservabilityConfigAction)

	cfgReq := &velez_api.GetObservabilityConfig_Request{}
	cfgResp, err := obsAPI.GetObservabilityConfig(ctx, cfgReq)
	require.NoError(t, err)

	cfg := cfgResp.GetConfig()

	cfg.GrafanaLink = &velez_api.ObservabilityToolLink{Source: domain.ToolLinkSourceInstance, ServiceName: grafFull}
	cfg.MetricsLink = &velez_api.ObservabilityToolLink{Source: domain.ToolLinkSourceInstance, ServiceName: vmFull}

	linkUpdReq := &velez_api.UpdateObservabilityConfig_Request{Config: cfg}
	linkUpdResp, err := obsAPI.UpdateObservabilityConfig(ctx, linkUpdReq)
	require.NoError(t, err)
	obsRequireTaskDone(t, env, linkUpdResp.GetEntityId(), linkUpdResp.GetAction())

	pluginState, _, foundPlugin := obsListPluginState(t, env)
	require.True(t, foundPlugin)
	require.Equal(t, velez_api.VervPlugin_running, pluginState)
}

func obsRequireExporterCount(t *testing.T, env *TestEnvironment, pgFull string, want int) {
	t.Helper()

	exporters, err := obsFindContainersByLabel(t.Context(), env.DockerClient(), labels.PostgresExporterLabel)
	require.NoError(t, err)

	got := 0

	for _, ex := range exporters {
		if ex.Labels[obsExporterForLabel] == pgFull {
			got++

			require.Equal(t, obsStateActive, ex.State)
		}
	}

	require.Equal(t, want, got, "exporter container count for "+pgFull)
}

func obsFindPgInstance(t *testing.T, env *TestEnvironment, serviceName string) *velez_api.PgInstance {
	t.Helper()

	listReq := &velez_api.ListPgInstances_Request{}
	resp, err := env.PgaasClient().ListPgInstances(t.Context(), listReq)
	require.NoError(t, err)

	for _, pg := range resp.GetInstances() {
		if pg.GetName() == serviceName {
			return pg
		}
	}

	require.FailNow(t, "pg instance not found in ListPgInstances", serviceName)

	return nil
}

func obsCreateLogWorkload(t *testing.T, env *TestEnvironment, name, marker string) {
	t.Helper()

	// parser.FromCommand splits on ASCII spaces only; tabs keep the script one argv item.
	cmd := "sh -c while\ttrue;do\techo\t" + marker + ";sleep\t1;done"
	req := &velez_api.CreateSmerd_Request{
		Name:         name,
		ImageName:    obsAlpineImage,
		Command:      proto.String(cmd),
		Environment:  environments.DefaultEnvironmentName,
		IgnoreConfig: true,
		Labels:       map[string]string{labels.VervServiceLabel: name},
		Settings: &velez_api.Container_Settings{
			Network: []*velez_api.NetworkBind{{NetworkName: clusterenv.VervNetwork}},
		},
	}

	_ = env.CreateSmerd(t, req)
	obsRequireRunningContainer(t, env, name)
}

func obsCreateEnvOnlyOTelWorkload(t *testing.T, env *TestEnvironment, name string) {
	t.Helper()

	req := &velez_api.CreateSmerd_Request{
		Name:        name,
		ImageName:   obsAlpineImage,
		Command:     proto.String("sleep 600"),
		Environment: environments.DefaultEnvironmentName,
		Env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4318",
		},
		IgnoreConfig: true,
		Labels:       map[string]string{labels.VervServiceLabel: name},
		Settings: &velez_api.Container_Settings{
			Network: []*velez_api.NetworkBind{{NetworkName: clusterenv.VervNetwork}},
		},
	}

	_ = env.CreateSmerd(t, req)
	obsRequireRunningContainer(t, env, name)
}

func obsDeployVervObservabilityService(t *testing.T, env *TestEnvironment, serviceName string) {
	t.Helper()

	vervIndexYAML := "version: \"1\"\nservice:\n  name: " + serviceName + "\n"
	deploymentYAML := "app:\n" +
		"  otel_port: 4317\n" +
		"  ports:\n" +
		"    - port: 8428\n" +
		"      protocol: tcp\n" +
		"      metrics: true\n" +
		"  labels:\n" +
		"    VERV_SERVICE: " + serviceName + "\n"

	tag := serviceName + ":obsverv"
	files := map[string]string{
		"vervonomicon.yaml": vervIndexYAML,
		"deployment.yaml":   deploymentYAML,
	}

	buildObsVervImage(t, env.DockerClient(), obsVMImage, tag, files)

	svcCreateReq := &velez_api.CreateService_Request{
		Name:        serviceName,
		Environment: environments.DefaultEnvironmentName,
	}
	_, err := env.ServiceApiClient().CreateService(t.Context(), svcCreateReq)
	require.NoError(t, err)

	deployReq := &velez_api.CreateDeploy_Request{
		ServiceName: serviceName,
		Environment: environments.DefaultEnvironmentName,
		Specification: &velez_api.CreateDeploy_Request_Vervonomicon{
			Vervonomicon: &velez_api.CreateDeploy_Request_FromVervonomicon{Image: tag},
		},
	}

	_, err = env.ServiceApiClient().CreateDeploy(t.Context(), deployReq)
	require.NoError(t, err)
}

func buildObsVervImage(
	t *testing.T, dockerAPI client.APIClient, baseImage, tag string, files map[string]string,
) {
	t.Helper()

	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)

	writeTarFile(t, tw, "Dockerfile", "FROM "+baseImage+"\nCOPY verv/ /verv/\n")

	for relPath, content := range files {
		writeTarFile(t, tw, path.Join("verv", relPath), content)
	}

	require.NoError(t, tw.Close())

	buildOpts := build.ImageBuildOptions{
		Tags:       []string{tag},
		Dockerfile: "Dockerfile",
		Remove:     true,
	}
	resp, err := dockerAPI.ImageBuild(t.Context(), bytes.NewReader(buf.Bytes()), buildOpts)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	requireBuildSucceeded(t, resp.Body)
}

func obsAlloyOTLPHTTPBase(t *testing.T, env *TestEnvironment) string {
	t.Helper()

	ctx := t.Context()
	docker := env.DockerClient()

	list, err := obsFindContainersByLabel(ctx, docker, labels.AlloyCollectorLabel)
	require.NoError(t, err)

	for _, item := range list {
		if item.Labels[labels.AlloyCollectorLabel] == "" || item.State != obsStateActive {
			continue
		}

		info, insErr := docker.ContainerInspect(ctx, item.ID)
		require.NoError(t, insErr)
		require.NotNil(t, info.NetworkSettings)

		ep, ok := info.NetworkSettings.Networks[clusterenv.VervNetwork]
		if ok && ep != nil && ep.IPAddress != "" {
			return "http://" + net.JoinHostPort(ep.IPAddress, strconv.Itoa(domain.AlloyOtlpHttpPort))
		}
	}

	require.FailNow(t, "no running Velez-managed Alloy container with verv IP found")

	return ""
}

func obsAssertRealOTLPTraceIngestion(
	t *testing.T, env *TestEnvironment, httpClient *http.Client, tempoFull, serviceName string,
) {
	t.Helper()

	traceIDBytes := make([]byte, obsTraceIDBytes)
	spanIDBytes := make([]byte, obsSpanIDBytes)

	_, err := crand.Read(traceIDBytes)
	require.NoError(t, err)

	_, err = crand.Read(spanIDBytes)
	require.NoError(t, err)

	traceIDHex := hex.EncodeToString(traceIDBytes)
	spanName := "obs-e2e-span-" + obsHexSuffix(t)
	now := time.Now()

	exportReq := buildObsOTLPPayload(serviceName, spanName, traceIDBytes, spanIDBytes, now)

	payload, err := proto.Marshal(exportReq)
	require.NoError(t, err)

	alloyOTLPBase := obsAlloyOTLPHTTPBase(t, env)
	ctx := t.Context()

	require.Eventually(t, func() bool {
		code, _, postErr := obsHTTPDo(
			ctx, httpClient, http.MethodPost, alloyOTLPBase+"/v1/traces",
			"", "", payload, "application/x-protobuf",
		)

		return postErr == nil && code == http.StatusOK
	}, obsTraceWait, obsPollEvery, "Alloy OTLP HTTP receiver must accept span")

	tempoCredsReq := &velez_api.GetTempoInstanceCredentials_Request{Name: tempoFull}
	tempoCreds, err := obsTempoAPI(env).GetTempoInstanceCredentials(ctx, tempoCredsReq)
	require.NoError(t, err)

	tempoBase := strings.TrimRight(tempoCreds.GetInternalEndpoint(), "/")
	require.NotEmpty(t, tempoBase)

	require.Eventually(t, func() bool {
		code, body, getErr := obsHTTPDo(
			ctx, httpClient, http.MethodGet, tempoBase+"/api/v2/traces/"+traceIDHex, "", "", nil, "",
		)

		return getErr == nil && code == http.StatusOK &&
			strings.Contains(string(body), spanName) && strings.Contains(string(body), serviceName)
	}, obsTraceWait, obsPollEvery, "Tempo must store ingested trace with expected span and service.name")

	traceQL := `{ resource.service.name = "` + serviceName + `" }`

	require.Eventually(t, func() bool {
		pollNow := time.Now()
		q := url.Values{
			"q":         {traceQL},
			obsStartKey: {strconv.FormatInt(pollNow.Add(-10*time.Minute).Unix(), 10)},
			obsEndKey:   {strconv.FormatInt(pollNow.Add(2*time.Minute).Unix(), 10)},
			obsLimitKey: {"20"},
		}

		code, body, getErr := obsHTTPDo(
			ctx, httpClient, http.MethodGet, tempoBase+"/api/search?"+q.Encode(), "", "", nil, "",
		)

		return getErr == nil && code == http.StatusOK && strings.Contains(string(body), traceIDHex)
	}, obsTraceSearchWait, obsPollEvery, "Tempo TraceQL search by service.name must find span trace ID")
}

func buildObsOTLPPayload(
	serviceName, spanName string, traceID, spanID []byte, now time.Time,
) *collectortracepb.ExportTraceServiceRequest {
	return &collectortracepb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{
			{
				Resource: &resourcepb.Resource{
					Attributes: []*commonpb.KeyValue{
						{
							Key: "service.name",
							Value: &commonpb.AnyValue{
								Value: &commonpb.AnyValue_StringValue{StringValue: serviceName},
							},
						},
					},
				},
				ScopeSpans: []*tracepb.ScopeSpans{
					{
						Spans: []*tracepb.Span{
							{
								TraceId:           traceID,
								SpanId:            spanID,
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
}

func obsDumpPGMetricsDiagnostics(t *testing.T, env *TestEnvironment, pgFull, vmBase string) {
	t.Helper()

	ctx := t.Context()
	httpClient := env.DindHttpClient()

	for _, expr := range []string{"pg_up", "up"} {
		rawURL := strings.TrimRight(vmBase, "/") + "/api/v1/query?" + url.Values{obsQueryKey: {expr}}.Encode()
		code, body, err := obsHTTPDo(ctx, httpClient, http.MethodGet, rawURL, "", "", nil, "")

		if len(body) > 4000 {
			body = body[:4000]
		}

		t.Logf("diagnostic VM query %s: code=%d err=%v body=%s", expr, code, err, string(body))
	}

	svcURL := strings.TrimRight(vmBase, "/") + "/api/v1/label/service/values"
	_, body, err := obsHTTPDo(ctx, httpClient, http.MethodGet, svcURL, "", "", nil, "")

	t.Logf("diagnostic VM service label values: err=%v body=%s", err, string(body))

	exporters, err := obsFindContainersByLabel(ctx, env.DockerClient(), labels.PostgresExporterLabel)
	if err != nil {
		return
	}

	for _, ex := range exporters {
		if ex.Labels[obsExporterForLabel] != pgFull {
			continue
		}

		info, insErr := env.DockerClient().ContainerInspect(ctx, ex.ID)
		if insErr != nil || info.NetworkSettings == nil {
			continue
		}

		for netName, ep := range info.NetworkSettings.Networks {
			if ep == nil || ep.IPAddress == "" {
				continue
			}

			mURL := "http://" + net.JoinHostPort(ep.IPAddress, strconv.Itoa(domain.PostgresExporterPort)) + "/metrics"
			mCode, mBody, mErr := obsHTTPDo(ctx, httpClient, http.MethodGet, mURL, "", "", nil, "")
			pgUpLines := make([]string, 0)

			for ln := range strings.SplitSeq(string(mBody), "\n") {
				if strings.HasPrefix(ln, "pg_up") {
					pgUpLines = append(pgUpLines, ln)
				}
			}

			t.Logf(
				"diagnostic exporter net=%s ip=%s code=%d err=%v pg_up=%v",
				netName, ep.IPAddress, mCode, mErr, pgUpLines,
			)
		}
	}
}

func obsVMHasPGUpSeries(
	ctx context.Context, httpClient *http.Client, vmBase, serviceName string,
) (bool, error) {
	q := url.Values{obsQueryKey: {`pg_up{service="` + serviceName + `"}`}}
	rawURL := strings.TrimRight(vmBase, "/") + "/api/v1/query?" + q.Encode()

	code, body, err := obsHTTPDo(ctx, httpClient, http.MethodGet, rawURL, "", "", nil, "")
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if code != http.StatusOK {
		return false, rerrors.Wrap(errObsUnexpectedStatus, "vm pg_up query status "+strconv.Itoa(code))
	}

	parsed := obsVMQueryResponse{}

	err = json.Unmarshal(body, &parsed)
	if err != nil {
		return false, rerrors.Wrap(err, "decoding vm pg_up query response")
	}

	for _, series := range parsed.Data.Result {
		if series.Metric["service"] == serviceName && len(series.Value) >= 2 {
			return true, nil
		}
	}

	return false, nil
}
