package observability

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/docker/docker/client"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	defaultMetricsPath        = "/metrics"
	toolLinkDialogHint        = "Link Grafana in Grafana plugin settings or this service's observability link dialog."
	reasonGrafanaNotLinked    = "grafana_not_linked"
	reasonContainerNotRunning = "service container not running"
)

type signalEvalInput struct {
	cfg                domain.ObservabilityConfig
	override           domain.ServiceObservabilityOverride
	serviceKey         string
	typeLabels         []string
	containerRunning   bool
	containerName      string
	containerLabels    map[string]string
	exposedPorts       []int
	descriptorOtelPort int
	grafanaBrowserURL  string
}

func (p *Plugin) GetServiceObservability(
	ctx context.Context, serviceKey string,
) (*velez_api.ServiceObservability, error) {
	key := strings.TrimSpace(serviceKey)
	if key == "" {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityServiceKeyRequired)
	}

	store, err := p.obsStorage()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	cfg, err := store.GetConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading observability config")
	}

	ov, err := store.GetServiceOverride(ctx, key)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading service observability override")
	}

	in, err := p.buildSignalEvalInput(ctx, key, cfg, ov)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return evaluateServiceSignals(in), nil
}

func (p *Plugin) UpdateServiceObservability(
	ctx context.Context, req *velez_api.UpdateServiceObservability_Request,
) (*velez_api.UpdateServiceObservability_Response, error) {
	serviceKey := strings.TrimSpace(req.GetServiceKey())
	if serviceKey == "" {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityServiceKeyRequired)
	}

	store, err := p.obsStorage()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	ov, err := store.GetServiceOverride(ctx, serviceKey)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading service observability override")
	}

	ov = cloneOverrideValue(ov)

	ov, err = applyGrafanaOverride(ov, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	ov, err = p.applyMetricsOverride(ctx, serviceKey, ov, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = persistOverrideIfNonEmpty(ctx, store, serviceKey, ov)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	protoCfg, err := p.applyLogScrapeToggle(ctx, serviceKey, req.LogScrapeEnabled)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.UpdateServiceObservability_Response{Config: protoCfg}

	if p.deps.JobsEngine != nil && (req.LogScrapeEnabled != nil || metricsOverrideRequested(req)) {
		err = p.enqueueAlloyApply(ctx)
		if err != nil {
			return nil, rerrors.Wrap(err, "service observability override saved, but Alloy apply enqueue failed")
		}

		resp.EntityId = applyAlloyEntityID
		resp.Action = jobs.ApplyObservabilityConfigAction
	}

	so, err := p.GetServiceObservability(ctx, serviceKey)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp.Observability = so

	return resp, nil
}

func (p *Plugin) buildSignalEvalInput(
	ctx context.Context, serviceKey string, cfg domain.ObservabilityConfig, ov domain.ServiceObservabilityOverride,
) (signalEvalInput, error) {
	in := signalEvalInput{
		cfg:        cfg,
		override:   ov,
		serviceKey: serviceKey,
	}

	svc, svcErr := p.getServiceInfo(ctx, serviceKey)

	in.typeLabels = typeLabelsFor(serviceKey, svc, svcErr == nil)

	api, apiErr := p.dockerAPI()
	if apiErr != nil {
		if svcErr != nil {
			return signalEvalInput{}, rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, serviceKey)
		}
	} else {
		err := fillContainerInfo(ctx, api, serviceKey, svcErr == nil, &in)
		if err != nil {
			return signalEvalInput{}, rerrors.Wrap(err)
		}
	}

	in.descriptorOtelPort = p.descriptorOtelPort(ctx, serviceKey)

	grafanaLink := cfg.GrafanaLink
	if ov.HasGrafanaOverride {
		grafanaLink = ov.GrafanaLink
	}

	browserURL, browserErr := p.resolveGrafanaBrowserURL(ctx, grafanaLink)
	if browserErr != nil {
		log.Ctx(ctx).Debug().Err(browserErr).Str("service", serviceKey).Msg("grafana browser url unresolved")
	} else {
		in.grafanaBrowserURL = browserURL
	}

	return in, nil
}

func (p *Plugin) getServiceInfo(ctx context.Context, serviceKey string) (domain.Service, error) {
	if p.deps.VervServices != nil {
		svc, err := p.deps.VervServices.Get(ctx, domain.GetServiceReq{Name: serviceKey})
		if err != nil {
			return domain.Service{}, rerrors.Wrap(err)
		}

		return svc, nil
	}

	if p.deps.Storage != nil && p.deps.Storage.Services() != nil {
		svc, err := p.deps.Storage.Services().GetByName(ctx, serviceKey)
		if err != nil {
			return domain.Service{}, rerrors.Wrap(err)
		}

		return svc, nil
	}

	return domain.Service{}, rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound)
}

func fillContainerInfo(
	ctx context.Context, api client.APIClient, serviceKey string, svcExists bool, in *signalEvalInput,
) error {
	list, err := findServiceContainers(ctx, api, serviceKey, "", false)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if len(list) == 0 {
		if !svcExists {
			return rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, "service "+serviceKey+" not found")
		}

		return nil
	}

	ordered := orderRunningFirst(list)
	item := ordered[0]

	info, err := inspectContainer(ctx, api, item.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	in.containerRunning = item.State == runningContainerState
	in.containerName = strings.TrimPrefix(info.Name, "/")

	if in.containerName == "" && len(item.Names) > 0 {
		in.containerName = strings.TrimPrefix(item.Names[0], "/")
	}

	if info.Config != nil {
		in.containerLabels = map[string]string{}
		maps.Copy(in.containerLabels, info.Config.Labels)
	}

	in.exposedPorts = exposedPrivatePorts(info)

	return nil
}

func applyGrafanaOverride(
	ov domain.ServiceObservabilityOverride, req *velez_api.UpdateServiceObservability_Request,
) (domain.ServiceObservabilityOverride, error) {
	if req.GetClearGrafanaOverride() {
		ov.HasGrafanaOverride = false
		ov.GrafanaLink = domain.ObservabilityToolLink{}

		return ov, nil
	}

	if req.GetGrafanaLink() == nil {
		return ov, nil
	}

	link := toolLinkFromProto(req.GetGrafanaLink())
	if link.Source == "" {
		return ov, nil
	}

	err := validateToolLink(link)
	if err != nil {
		return domain.ServiceObservabilityOverride{}, rerrors.Wrap(err)
	}

	ov.HasGrafanaOverride = true
	ov.GrafanaLink = link

	return ov, nil
}

func (p *Plugin) applyMetricsOverride(
	ctx context.Context, serviceKey string, ov domain.ServiceObservabilityOverride,
	req *velez_api.UpdateServiceObservability_Request,
) (domain.ServiceObservabilityOverride, error) {
	if req.GetClearMetricsOverride() {
		ov.MetricsPortEnabled = nil
		ov.MetricsPort = 0
		ov.MetricsPath = ""

		return ov, nil
	}

	if req.MetricsPortEnabled == nil {
		return ov, nil
	}

	enabled := req.GetMetricsPortEnabled()

	ov.MetricsPortEnabled = &enabled

	if req.GetMetricsPort() != 0 {
		ov.MetricsPort = req.GetMetricsPort()
	}

	if req.GetMetricsPath() != "" {
		ov.MetricsPath = strings.TrimSpace(req.GetMetricsPath())
	}

	if enabled && ov.MetricsPort == 0 {
		ov.MetricsPort = uint32(p.firstExposedTCPPort(ctx, serviceKey))
	}

	if enabled && ov.MetricsPath == "" {
		ov.MetricsPath = defaultMetricsPath
	}

	return ov, nil
}

func (p *Plugin) firstExposedTCPPort(ctx context.Context, serviceKey string) int {
	api, err := p.dockerAPI()
	if err != nil {
		return 0
	}

	list, err := findServiceContainers(ctx, api, serviceKey, "", true)
	if err != nil || len(list) == 0 {
		return 0
	}

	info, err := inspectContainer(ctx, api, orderRunningFirst(list)[0].ID)
	if err != nil {
		return 0
	}

	ports := exposedPrivatePorts(info)
	if len(ports) == 0 {
		return 0
	}

	return ports[0]
}

func (p *Plugin) applyLogScrapeToggle(
	ctx context.Context, serviceKey string, enabledPtr *bool,
) (*velez_api.ObservabilityConfig, error) {
	store, err := p.obsStorage()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	cfg, err := store.GetConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if enabledPtr != nil {
		cfg.LogScrape = domain.WithServiceLogScrape(cfg.LogScrape, serviceKey, *enabledPtr)
		cfg.LogScrape = normalizeScrapePolicy(cfg.LogScrape)

		cfg, err = store.SaveConfig(ctx, cfg)
		if err != nil {
			return nil, rerrors.Wrap(err, "error saving log scrape policy")
		}
	}

	return configToProto(cfg), nil
}

func metricsOverrideRequested(req *velez_api.UpdateServiceObservability_Request) bool {
	return req.MetricsPortEnabled != nil || req.GetClearMetricsOverride() ||
		req.MetricsPort != nil || req.MetricsPath != nil
}

func (p *Plugin) enqueueAlloyApply(ctx context.Context) error {
	if p.deps.JobsEngine == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityJobsEngineUnavailable)
	}

	payload := &velez_api.ApplyObservabilityConfigTaskPayload{Force: true}

	_, err := p.deps.JobsEngine.Enqueue(ctx, applyAlloyEntityID, jobs.ApplyObservabilityConfigAction, payload)
	if err != nil {
		return rerrors.Wrap(err, "error enqueueing Alloy apply task")
	}

	return nil
}

func (p *Plugin) descriptorOtelPort(ctx context.Context, serviceKey string) int {
	if p.deps.Storage == nil || p.deps.Storage.Vervonomicons() == nil {
		return 0
	}

	files, err := p.deps.Storage.Vervonomicons().Get(ctx, serviceKey)
	if err != nil || len(files) == 0 {
		return 0
	}

	raw, ok := files["deployment.yaml"]
	if !ok {
		return 0
	}

	var dep verv.Deployment

	err = yaml.Unmarshal(raw, &dep)
	if err != nil {
		return 0
	}

	return dep.App.OtelPort
}

func typeLabelsFor(serviceKey string, svc domain.Service, svcOK bool) []string {
	if svcOK && len(svc.Labels) > 0 {
		return slices.Clone(svc.Labels)
	}

	return domain.ClassifyService(serviceKey, "", false)
}

func cloneOverrideValue(ov domain.ServiceObservabilityOverride) domain.ServiceObservabilityOverride {
	return domain.ServiceObservabilityOverride{
		HasGrafanaOverride: ov.HasGrafanaOverride,
		GrafanaLink:        ov.GrafanaLink,
		MetricsPortEnabled: copyBoolPtr(ov.MetricsPortEnabled),
		MetricsPort:        ov.MetricsPort,
		MetricsPath:        ov.MetricsPath,
	}
}

func isOverrideEmpty(ov domain.ServiceObservabilityOverride) bool {
	return !ov.HasGrafanaOverride && ov.MetricsPortEnabled == nil && ov.MetricsPort == 0 && ov.MetricsPath == ""
}

func persistOverrideIfNonEmpty(
	ctx context.Context, store storage.ObservabilityStorage, serviceKey string, ov domain.ServiceObservabilityOverride,
) error {
	if isOverrideEmpty(ov) {
		err := store.DeleteServiceOverride(ctx, serviceKey)
		if err != nil {
			return rerrors.Wrap(err)
		}

		return nil
	}

	_, err := store.UpsertServiceOverride(ctx, serviceKey, ov)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func evaluateServiceSignals(in signalEvalInput) *velez_api.ServiceObservability {
	defaults := domain.DefaultObservabilityConfig()
	scrapeEnabled := in.cfg.LogScrape.ShouldScrape(in.serviceKey, in.containerName)
	ruleSummary := in.cfg.LogScrape.ScrapeRuleSummary(in.serviceKey, in.containerName)

	grafanaLink := in.cfg.GrafanaLink
	if in.override.HasGrafanaOverride {
		grafanaLink = in.override.GrafanaLink
	}

	grafanaLinked := isLinkLinked(grafanaLink)
	browserURL := in.grafanaBrowserURL

	if browserURL == "" && grafanaLink.Source == domain.ToolLinkSourceExternal {
		browserURL = strings.TrimRight(grafanaLink.ExternalURL, "/")
	}

	serviceType := serviceTypeLabelOf(in.typeLabels)
	logsSig := evalLogsSignal(in, defaults, grafanaLinked, browserURL, serviceType, scrapeEnabled, ruleSummary)
	metricsSig, metricsPort := evalMetricsSignal(in, defaults, grafanaLinked, browserURL, serviceType)
	tracesSig := evalTracesSignal(in, defaults, grafanaLinked, browserURL, serviceType)

	return &velez_api.ServiceObservability{
		Logs:              logsSig,
		Metrics:           metricsSig,
		Traces:            tracesSig,
		GrafanaBrowserUrl: browserURL,
		MetricsPort:       uint32(max(metricsPort, 0)),
	}
}

func evalLogsSignal(
	in signalEvalInput, defaults domain.ObservabilityConfig, grafanaLinked bool,
	browserURL, serviceType string, scrapeEnabled bool, ruleSummary string,
) *velez_api.ObservabilitySignal {
	base := &velez_api.ObservabilitySignal{ScrapingEnabled: scrapeEnabled, ScrapeRuleSummary: ruleSummary}

	switch {
	case !grafanaLinked:
		base.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_NOT_LINKED
		base.Reason = reasonGrafanaNotLinked
		base.Tooltip = "Observability tool (Grafana) is not linked. " + toolLinkDialogHint

		return base
	case !in.containerRunning:
		base.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		base.Reason = reasonContainerNotRunning
		base.Tooltip = "Service container is not running. Start the service to collect logs; " +
			"configure scrape policy in Grafana plugin → Log collection."

		return base
	case !scrapeEnabled:
		base.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		base.Reason = "log collection disabled by policy (" + ruleSummary + ")"
		base.Tooltip = "Log collection is disabled for this service (" + ruleSummary + "). " +
			"Enable in Grafana plugin → Log collection."

		return base
	}

	tmpl := selectSignalTemplate(in.cfg.LogsTemplates, defaults.LogsTemplates.DefaultURL, in.typeLabels)
	url := resolveTemplateURL(browserURL, tmpl, in.serviceKey, serviceType, in.containerName)

	if url == "" {
		base.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		base.Reason = "logs URL template or Grafana browser URL missing"
		base.Tooltip = "Logs link URL is empty — publish Grafana port or set browser URL " +
			"and a logs template in Grafana plugin settings."

		return base
	}

	base.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED
	base.Url = url
	base.Reason = "log collection enabled"
	base.Tooltip = "Log collection enabled (" + ruleSummary + "). Configure in Grafana plugin → Log collection."

	return base
}

func effectiveMetricsConfig(in signalEvalInput) (int, string, bool) {
	port := 0
	path := defaultMetricsPath
	enabled := false

	labelPort, convErr := strconv.Atoi(in.containerLabels[labels.MetricsPortLabel])
	if convErr == nil && labelPort > 0 {
		port = labelPort
		enabled = true
	}

	if labelPath := strings.TrimSpace(in.containerLabels[labels.MetricsPathLabel]); labelPath != "" {
		path = labelPath
	}

	if in.override.MetricsPortEnabled != nil {
		enabled = *in.override.MetricsPortEnabled
	}

	if in.override.MetricsPort != 0 {
		port = int(in.override.MetricsPort)
	}

	if in.override.MetricsPath != "" {
		path = in.override.MetricsPath
	}

	if enabled && port == 0 && len(in.exposedPorts) > 0 {
		port = in.exposedPorts[0]
	}

	return port, path, enabled
}

func evalMetricsSignal(
	in signalEvalInput, defaults domain.ObservabilityConfig, grafanaLinked bool,
	browserURL, serviceType string,
) (*velez_api.ObservabilitySignal, int) {
	port, path, enabled := effectiveMetricsConfig(in)
	portStr := strconv.Itoa(port)
	sig := &velez_api.ObservabilitySignal{}

	switch {
	case !grafanaLinked:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_NOT_LINKED
		sig.Reason = reasonGrafanaNotLinked
		sig.Tooltip = "Observability tool (Grafana) is not linked. " + toolLinkDialogHint
	case !in.containerRunning:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		sig.Reason = reasonContainerNotRunning
		sig.Tooltip = "Service container is not running — start the service before viewing metrics."
	case !enabled || port == 0:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		if enabled && port == 0 {
			sig.Reason = "no metrics port specified"
			sig.Tooltip = "Metrics collection is enabled, but no metrics port specified — " +
				"set metrics_port explicitly or mark a port in .verv."
		} else {
			sig.Reason = "metrics port disabled"
			sig.Tooltip = "No metrics port enabled for this service — " +
				"set metrics: true on a port in .verv deployment.yaml or enable a metrics port here."
		}
	case !isLinkLinked(in.cfg.MetricsLink):
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		sig.Reason = "VictoriaMetrics not linked"
		sig.Tooltip = "Metrics port " + portStr + " is enabled, but VictoriaMetrics is not linked — " +
			"connect VictoriaMetrics in Grafana plugin settings."
	default:
		tmpl := selectSignalTemplate(in.cfg.MetricsTemplates, defaults.MetricsTemplates.DefaultURL, in.typeLabels)
		url := resolveTemplateURL(browserURL, tmpl, in.serviceKey, serviceType, in.containerName)

		if url == "" {
			sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
			sig.Reason = "metrics URL template or Grafana browser URL missing"
			sig.Tooltip = "Metrics URL is unavailable — publish Grafana port or set browser URL in Grafana plugin settings."
		} else {
			sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED
			sig.Url = url
			sig.Reason = "metrics port " + portStr + " enabled and VictoriaMetrics linked"
			sig.Tooltip = "Metrics enabled on port " + portStr + " (path " + path + "). Open metrics dashboard in Grafana."
		}
	}

	return sig, port
}

func evalTracesSignal(
	in signalEvalInput, defaults domain.ObservabilityConfig, grafanaLinked bool,
	browserURL, serviceType string,
) *velez_api.ObservabilitySignal {
	otelPort := in.descriptorOtelPort
	labelPort, convErr := strconv.Atoi(in.containerLabels[labels.OtelPortLabel])

	if convErr == nil && labelPort > 0 {
		otelPort = labelPort
	}

	otelSet := otelPort > 0
	tracesLinked := isLinkLinked(in.cfg.TracesLink)
	sig := &velez_api.ObservabilitySignal{}

	switch {
	case !grafanaLinked:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_NOT_LINKED
		sig.Reason = reasonGrafanaNotLinked
		sig.Tooltip = "Observability tool (Grafana) is not linked. " + toolLinkDialogHint
	case !in.containerRunning:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		sig.Reason = reasonContainerNotRunning
		sig.Tooltip = "Service container is not running — start the service to export traces."
	case !otelSet:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		sig.Reason = "otel_port is not set in .verv deployment.yaml"
		sig.Tooltip = "Traces require otel_port in .verv deployment.yaml for this service (not just an env var). " +
			"Add otel_port and redeploy the service."
	case !tracesLinked:
		sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
		sig.Reason = "otel_port is set, but traces destination is not linked"
		sig.Tooltip = "otel_port is set, but no traces destination (Tempo) is linked in Grafana plugin settings. " +
			"Link Tempo in Grafana plugin → Link."
	default:
		tmpl := selectSignalTemplate(in.cfg.TracesTemplates, defaults.TracesTemplates.DefaultURL, in.typeLabels)
		url := resolveTemplateURL(browserURL, tmpl, in.serviceKey, serviceType, in.containerName)

		if url == "" {
			sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED
			sig.Reason = "traces URL template or Grafana browser URL missing"
			sig.Tooltip = "Traces URL is unavailable — publish Grafana port or set browser URL in Grafana plugin settings."
		} else {
			sig.State = velez_api.ObservabilitySignalState_OBSERVABILITY_SIGNAL_STATE_UNLOCKED
			sig.Url = url
			sig.Reason = "otel_port set and traces destination linked"
			sig.Tooltip = "Traces enabled (otel_port set, Tempo linked). Configure traces template in Grafana plugin settings."
		}
	}

	return sig
}
