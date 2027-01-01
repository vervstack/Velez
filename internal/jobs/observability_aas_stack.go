package jobs

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	obsGrafanaProvisionTimeout = 2 * time.Minute
	grafanaAnalyticsEnvKey     = "GF_ANALYTICS_REPORTING_ENABLED"
	grafanaDatasourceURLAPI    = "/api/datasources"
	grafanaHealthAPI           = "/api/health"
	grafanaDashboardByUIDBase  = "/api/dashboards/uid/"
)

type planGrafanaStackJob struct {
	payload *velez_api.CreateGrafanaInstanceTaskPayload
}

type waitGrafanaInstanceJob struct {
	deps        ObservabilityAASJobsDeps
	envName     string
	serviceName string
	payload     *velez_api.CreateGrafanaInstanceTaskPayload
}

type syncGrafanaPluginLinksJob struct {
	storage storage.Storage
	payload *velez_api.CreateGrafanaInstanceTaskPayload
}

type enqueueObservabilityApplyJob struct {
	engine  Engine
	payload *velez_api.CreateGrafanaInstanceTaskPayload
}

type stackLinkInputs struct {
	linkPlugin     bool
	grafanaService string
	lokiService    string
	vmService      string
	tempoService   string
	enableLoki     bool
	enableVM       bool
	enableTempo    bool
}

type grafanaDatasourceAPIItem struct {
	UID string `json:"uid"`
}

type grafanaDashboardBody struct {
	UID string `json:"uid"`
}

type grafanaDashboardAPIResponse struct {
	Dashboard grafanaDashboardBody `json:"dashboard"`
}

func (j *planGrafanaStackJob) Do(_ context.Context) error {
	req := j.payload.GetRequest()
	if req == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	bare, err := domain.GrafanaBareName(req.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if req.GetIncludeLoki() || j.payload.GetLokiServiceName() != "" {
		if j.payload.GetLokiServiceName() == "" {
			j.payload.LokiServiceName = labels.LokiNamePrefix + bare
		}

		j.payload.LokiInternalUrl = internalObsHTTPURL(j.payload.GetLokiServiceName(), domain.LokiDefaultPort)
	}

	if req.GetIncludeVictoriaMetrics() || j.payload.GetVmServiceName() != "" {
		if j.payload.GetVmServiceName() == "" {
			j.payload.VmServiceName = labels.VictoriaMetricsNamePrefix + bare
		}

		j.payload.VmInternalUrl = internalObsHTTPURL(j.payload.GetVmServiceName(), domain.VictoriaMetricsDefaultPort)
	}

	if req.GetIncludeTempo() || j.payload.GetTempoServiceName() != "" {
		if j.payload.GetTempoServiceName() == "" {
			j.payload.TempoServiceName = labels.TempoNamePrefix + bare
		}

		j.payload.TempoInternalUrl = internalObsHTTPURL(j.payload.GetTempoServiceName(), domain.TempoDefaultPort)
	}

	if req.GetIncludeLoki() || req.GetIncludeVictoriaMetrics() || req.GetIncludeTempo() || req.GetIncludeAlloy() {
		j.payload.LinkPlugin = true
	}

	return nil
}

func (j *waitGrafanaInstanceJob) Do(ctx context.Context) error {
	if j.deps.Engine == nil || j.deps.RuntimeResolver == nil || j.deps.Secrets == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	err := waitForSmerdDeployAfter(
		ctx, j.deps.Engine, j.envName, j.serviceName, obsPayloadBaselineID(j.payload),
	)
	if err != nil {
		return rerrors.Wrap(err, "error waiting for grafana create_smerd deploy")
	}

	bare, err := domain.GrafanaBareName(j.payload.GetRequest().GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	pw, err := j.deps.Secrets.Get(ctx, domain.GrafanaAdminPasswordSecretRef(bare))
	if err != nil {
		return rerrors.Wrap(err, "error reading grafana admin password for readiness check")
	}

	eps, err := grafanaEndpointsFromTask(ctx, j.deps.Storage, j.payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.deps.RuntimeResolver.Runtime(ctx, j.envName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	return waitForGrafanaProvisioned(ctx, rt, j.serviceName, pw, grafanaDatasourceUIDs(eps))
}

func (j *syncGrafanaPluginLinksJob) Do(ctx context.Context) error {
	if j.storage == nil {
		return nil
	}

	obsStorage := storage.ObservabilityOf(j.storage)
	if obsStorage == nil {
		return nil
	}

	cfg, err := obsStorage.GetConfig(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error reading observability config")
	}

	bare, err := domain.GrafanaBareName(j.payload.GetRequest().GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	in := stackLinkInputs{
		linkPlugin:     j.payload.GetLinkPlugin(),
		grafanaService: labels.GrafanaNamePrefix + bare,
		lokiService:    firstNonEmpty(j.payload.GetLokiServiceName(), labels.LokiNamePrefix+bare),
		vmService:      firstNonEmpty(j.payload.GetVmServiceName(), labels.VictoriaMetricsNamePrefix+bare),
		tempoService:   firstNonEmpty(j.payload.GetTempoServiceName(), labels.TempoNamePrefix+bare),
		enableLoki:     j.payload.GetRequest().GetIncludeLoki() || j.payload.GetLokiServiceName() != "",
		enableVM:       j.payload.GetRequest().GetIncludeVictoriaMetrics() || j.payload.GetVmServiceName() != "",
		enableTempo:    j.payload.GetRequest().GetIncludeTempo() || j.payload.GetTempoServiceName() != "",
	}

	updated := applyStackLinksToConfig(cfg, in)

	_, err = obsStorage.SaveConfig(ctx, updated)
	if err != nil {
		return rerrors.Wrap(err, "error saving observability config after grafana stack")
	}

	return nil
}

func (j *enqueueObservabilityApplyJob) Do(ctx context.Context) error {
	if !j.payload.GetRequest().GetIncludeAlloy() && !j.payload.GetLinkPlugin() {
		return nil
	}

	if j.engine == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	payload := &velez_api.ApplyObservabilityConfigTaskPayload{Force: true}

	_, err := j.engine.Enqueue(ctx, obsApplyEntityID, ApplyObservabilityConfigAction, payload)
	if err != nil {
		return rerrors.Wrap(err, "error enqueuing observability config apply task")
	}

	return nil
}

func applyStackLinksToConfig(cfg domain.ObservabilityConfig, in stackLinkInputs) domain.ObservabilityConfig {
	out := cfg

	if in.linkPlugin || strings.TrimSpace(cfg.GrafanaLink.Source) == "" {
		out.GrafanaLink = domain.ObservabilityToolLink{
			Source:      domain.ToolLinkSourceInstance,
			ServiceName: in.grafanaService,
		}
	}

	if in.enableLoki && shouldSetBackendLink(cfg.LogsLink, in.lokiService) {
		out.LogsLink = domain.ObservabilityToolLink{
			Source:      domain.ToolLinkSourceInstance,
			ServiceName: in.lokiService,
		}
	}

	if in.enableVM && shouldSetBackendLink(cfg.MetricsLink, in.vmService) {
		out.MetricsLink = domain.ObservabilityToolLink{
			Source:      domain.ToolLinkSourceInstance,
			ServiceName: in.vmService,
		}
	}

	if in.enableTempo && shouldSetBackendLink(cfg.TracesLink, in.tempoService) {
		out.TracesLink = domain.ObservabilityToolLink{
			Source:      domain.ToolLinkSourceInstance,
			ServiceName: in.tempoService,
		}
	}

	defaults := domain.DefaultObservabilityConfig()
	mergeObsTemplateDefaults(&out.MetricsTemplates, defaults.MetricsTemplates)
	mergeObsTemplateDefaults(&out.LogsTemplates, defaults.LogsTemplates)
	mergeObsTemplateDefaults(&out.TracesTemplates, defaults.TracesTemplates)

	return out
}

func shouldSetBackendLink(link domain.ObservabilityToolLink, target string) bool {
	if target == "" {
		return false
	}

	isEmpty := link.Source == "" && link.ServiceName == "" && link.ExternalURL == ""

	return isEmpty || link.ServiceName == target
}

func mergeObsTemplateDefaults(dst *domain.ObservabilityUrlTemplates, def domain.ObservabilityUrlTemplates) {
	if dst.DefaultURL == "" {
		dst.DefaultURL = def.DefaultURL
	}

	if len(def.TypeOverrides) == 0 {
		return
	}

	copied := make(map[string]string, len(dst.TypeOverrides)+len(def.TypeOverrides))
	maps.Copy(copied, dst.TypeOverrides)

	for k, v := range def.TypeOverrides {
		if _, exists := copied[k]; !exists {
			copied[k] = v
		}
	}

	dst.TypeOverrides = copied
}

func buildGrafanaDeployExtras(
	ctx context.Context, deps ObservabilityAASJobsDeps, p *velez_api.CreateGrafanaInstanceTaskPayload, serviceName string,
) (map[string]string, []*velez_api.FileConfig, []verv.VolumeMount, error) {
	if deps.Secrets == nil {
		return nil, nil, nil, rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	bare, err := domain.GrafanaBareName(p.GetRequest().GetName())
	if err != nil {
		return nil, nil, nil, rerrors.Wrap(err)
	}

	pw, err := deps.Secrets.Get(ctx, domain.GrafanaAdminPasswordSecretRef(bare))
	if err != nil {
		return nil, nil, nil, rerrors.Wrap(err, "error reading grafana admin password")
	}

	if pw == "" {
		return nil, nil, nil, rerrors.Wrap(user_errors.ErrGrafanaAdminPasswordNotFound)
	}

	eps, err := grafanaEndpointsFromTask(ctx, deps.Storage, p)
	if err != nil {
		return nil, nil, nil, rerrors.Wrap(err)
	}

	dsYAML, err := buildGrafanaDatasourceYAML(eps)
	if err != nil {
		return nil, nil, nil, rerrors.Wrap(err)
	}

	env := map[string]string{
		domain.GrafanaAdminUserEnv:     domain.GrafanaDefaultAdminUser,
		domain.GrafanaAdminPasswordEnv: pw,
		grafanaAnalyticsEnvKey:         "false",
	}

	extraVols := []verv.VolumeMount{
		{Name: serviceName + obsDashVolumeSuffix, Path: grafanaDashboardJSONDir},
	}

	return env, grafanaProvisioningPlain(dsYAML), extraVols, nil
}

func grafanaEndpointsFromTask(
	ctx context.Context, stg storage.Storage, p *velez_api.CreateGrafanaInstanceTaskPayload,
) (grafanaDatasourceEndpoints, error) {
	eps := grafanaDatasourceEndpoints{
		LokiURL:  p.GetLokiInternalUrl(),
		VMURL:    p.GetVmInternalUrl(),
		TempoURL: p.GetTempoInternalUrl(),
	}

	if eps.LokiURL == "" && p.GetLokiServiceName() != "" {
		eps.LokiURL = internalObsHTTPURL(p.GetLokiServiceName(), domain.LokiDefaultPort)
	}

	if eps.VMURL == "" && p.GetVmServiceName() != "" {
		eps.VMURL = internalObsHTTPURL(p.GetVmServiceName(), domain.VictoriaMetricsDefaultPort)
	}

	if eps.TempoURL == "" && p.GetTempoServiceName() != "" {
		eps.TempoURL = internalObsHTTPURL(p.GetTempoServiceName(), domain.TempoDefaultPort)
	}

	obsStorage := storage.ObservabilityOf(stg)
	if obsStorage == nil {
		return eps, nil
	}

	cfg, err := obsStorage.GetConfig(ctx)
	if err != nil {
		return grafanaDatasourceEndpoints{}, rerrors.Wrap(err, "error reading observability config for datasources")
	}

	if eps.LokiURL == "" {
		eps.LokiURL = toolLinkURL(cfg.LogsLink, domain.LokiDefaultPort)
	}

	if eps.VMURL == "" {
		eps.VMURL = toolLinkURL(cfg.MetricsLink, domain.VictoriaMetricsDefaultPort)
	}

	if eps.TempoURL == "" {
		eps.TempoURL = toolLinkURL(cfg.TracesLink, domain.TempoDefaultPort)
	}

	return eps, nil
}

func toolLinkURL(link domain.ObservabilityToolLink, defaultPort int) string {
	if link.Source == domain.ToolLinkSourceInstance && link.ServiceName != "" {
		return internalObsHTTPURL(link.ServiceName, defaultPort)
	}

	return strings.TrimRight(strings.TrimSpace(link.ExternalURL), "/")
}

func waitForGrafanaProvisioned(
	ctx context.Context, rt container_runtime.ContainerRuntime, serviceName, password string, expectedUIDs []string,
) error {
	waitCtx, cancel := context.WithTimeout(ctx, obsGrafanaProvisionTimeout)
	defer cancel()

	client := &http.Client{Timeout: obsHTTPClientTimeout}

	for {
		baseURL, _, err := obsContainerBaseURLAndState(waitCtx, rt, grafanaObsSpec, serviceName)
		if err == nil && baseURL != "" &&
			grafanaProvisionedOnce(waitCtx, client, baseURL, password, expectedUIDs) {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrGrafanaProvisioningNotLoaded, serviceName)
		case <-time.After(obsHTTPPollInterval):
		}
	}
}

func grafanaProvisionedOnce(
	ctx context.Context, client *http.Client, baseURL, password string, expectedUIDs []string,
) bool {
	code, _, err := obsHTTPGet(ctx, client, baseURL+grafanaHealthAPI, domain.GrafanaDefaultAdminUser, password)
	if err != nil || code != http.StatusOK {
		return false
	}

	code, body, err := obsHTTPGet(ctx, client, baseURL+grafanaDatasourceURLAPI, domain.GrafanaDefaultAdminUser, password)
	if err != nil || code != http.StatusOK {
		return false
	}

	items := make([]grafanaDatasourceAPIItem, 0)

	unmarshalErr := json.Unmarshal(body, &items)
	if unmarshalErr != nil {
		return false
	}

	present := make(map[string]struct{}, len(items))
	for _, item := range items {
		present[item.UID] = struct{}{}
	}

	for _, uid := range expectedUIDs {
		if _, ok := present[uid]; !ok {
			return false
		}
	}

	return grafanaDashboardExists(ctx, client, baseURL, password, domain.GrafanaDashboardServiceID) &&
		grafanaDashboardExists(ctx, client, baseURL, password, domain.GrafanaDashboardPgID)
}

func grafanaDashboardExists(
	ctx context.Context, client *http.Client, baseURL, password, uid string,
) bool {
	url := baseURL + grafanaDashboardByUIDBase + uid

	code, body, err := obsHTTPGet(ctx, client, url, domain.GrafanaDefaultAdminUser, password)
	if err != nil || code != http.StatusOK {
		return false
	}

	parsed := grafanaDashboardAPIResponse{}

	unmarshalErr := json.Unmarshal(body, &parsed)
	if unmarshalErr != nil {
		return false
	}

	return parsed.Dashboard.UID == uid
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}
