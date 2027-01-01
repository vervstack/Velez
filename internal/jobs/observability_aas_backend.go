package jobs

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	obsPasswordBytes      = 24
	obsDataVolumeSuffix   = "-data"
	obsDashVolumeSuffix   = "-dashboards"
	obsHTTPReadyTimeout   = 90 * time.Second
	obsDeployWaitTimeout  = 4 * time.Minute
	obsHTTPPollInterval   = 2 * time.Second
	obsHTTPClientTimeout  = 10 * time.Second
	obsMaxHTTPBodyBytes   = 4 * 1024 * 1024
	obsTCPPortSuffix      = "/tcp"
	obsDefaultEnvHTTPHost = "127.0.0.1"
	obsLabelTrue          = "true"
	obsPortCap            = 1
)

var (
	lokiObsSpec = obsBackendSpec{
		engine:         domain.ObservabilityEngineLoki,
		descriptor:     "loki",
		prefix:         labels.LokiNamePrefix,
		markerLabel:    labels.LokiInstanceLabel,
		port:           domain.LokiDefaultPort,
		defaultPublish: false,
		readyPath:      "/ready",
		secretScope:    domain.ObservabilityEngineLoki,
		serviceNameOf:  domain.LokiServiceName,
		bareNameOf:     domain.LokiBareName,
	}
	victoriaMetricsObsSpec = obsBackendSpec{
		engine:         domain.ObservabilityEngineVictoriaMetrics,
		descriptor:     "victoriametrics",
		prefix:         labels.VictoriaMetricsNamePrefix,
		markerLabel:    labels.VictoriaMetricsInstanceLabel,
		port:           domain.VictoriaMetricsDefaultPort,
		defaultPublish: false,
		readyPath:      "/health",
		secretScope:    domain.ObservabilityEngineVictoriaMetrics,
		serviceNameOf:  domain.VictoriaMetricsServiceName,
		bareNameOf:     domain.VictoriaMetricsBareName,
	}
	tempoObsSpec = obsBackendSpec{
		engine:         domain.ObservabilityEngineTempo,
		descriptor:     "tempo",
		prefix:         labels.TempoNamePrefix,
		markerLabel:    labels.TempoInstanceLabel,
		port:           domain.TempoDefaultPort,
		defaultPublish: false,
		readyPath:      "/ready",
		secretScope:    domain.ObservabilityEngineTempo,
		serviceNameOf:  domain.TempoServiceName,
		bareNameOf:     domain.TempoBareName,
	}
	grafanaObsSpec = obsBackendSpec{
		engine:         domain.ObservabilityEngineGrafana,
		descriptor:     "grafana",
		prefix:         labels.GrafanaNamePrefix,
		markerLabel:    labels.GrafanaInstanceLabel,
		port:           domain.GrafanaDefaultPort,
		defaultPublish: true,
		readyPath:      "/api/health",
		secretScope:    domain.SecretScopeGrafana,
		serviceNameOf:  domain.GrafanaServiceName,
		bareNameOf:     domain.GrafanaBareName,
	}
)

type obsBackendSpec struct {
	engine         string
	descriptor     string
	prefix         string
	markerLabel    string
	port           int
	defaultPublish bool
	readyPath      string
	secretScope    string
	serviceNameOf  func(string) (string, error)
	bareNameOf     func(string) (string, error)
}

type obsRequestView interface {
	GetName() string
	GetBox() string
	GetIsPortPublished() bool
	GetPort() uint32
	GetOwnerService() string
}

type obsDeployParams struct {
	serviceName string
	bareName    string
	envName     string
	box         string
	publish     bool
	hostPort    uint32
	env         map[string]string
	plain       []*velez_api.FileConfig
	extraVols   []verv.VolumeMount
}

type obsBaselineField struct {
	get func() *int64
	set func(*int64)
}

func (f *obsBaselineField) GetDeployBaselineTaskId() int64 {
	if ptr := f.get(); ptr != nil {
		return *ptr
	}

	return 0
}

func (f *obsBaselineField) HasDeployBaselineTaskId() bool {
	return f.get() != nil
}

func (f *obsBaselineField) SetDeployBaselineTaskId(v int64) {
	f.set(&v)
}

func internalObsHTTPURL(host string, port int) string {
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}

func obsCreateEnvName() string {
	return environments.DefaultEnvironmentName
}

func resolveObsBackendRequest(
	ctx context.Context, boxes vervonomicon.BoxLookup, spec obsBackendSpec, params obsDeployParams,
) (verv.Descriptor, *velez_api.CreateSmerd_Request, error) {
	files, err := builtin.Read(spec.descriptor)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrapf(err, "error reading builtin %s descriptor", spec.descriptor)
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, params.envName)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error merging observability descriptor")
	}

	descriptor.Source = verv.SourceKindBuiltin

	if params.box != "" {
		descriptor.Deployment.App.Box = params.box
	}

	ports := make([]verv.Port, 0, obsPortCap)

	if params.publish {
		for _, p := range descriptor.Deployment.App.Ports {
			if p.Port != spec.port {
				continue
			}

			p.ExposeTo = int(params.hostPort)
			ports = append(ports, p)
		}
	}

	descriptor.Deployment.App.Ports = ports

	volumes := make([]verv.VolumeMount, 0, len(descriptor.Deployment.App.Volumes)+len(params.extraVols))
	for _, v := range descriptor.Deployment.App.Volumes {
		v.Name = params.serviceName + obsDataVolumeSuffix
		volumes = append(volumes, v)
	}

	volumes = append(volumes, params.extraVols...)
	descriptor.Deployment.App.Volumes = volumes

	resolver := vervonomicon.NewBoxResolver(boxes)

	smerdReq, err := resolver.ResolveRequest(ctx, descriptor, params.envName, "")
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error resolving observability deploy request")
	}

	smerdReq.Name = params.serviceName

	if smerdReq.Labels == nil {
		smerdReq.Labels = make(map[string]string)
	}

	smerdReq.Labels[labels.VervServiceLabel] = params.serviceName
	smerdReq.Labels[labels.DisplayNameLabel] = params.bareName
	smerdReq.Labels[spec.markerLabel] = params.serviceName
	smerdReq.Plain = params.plain
	smerdReq.UseImagePorts = false

	setRequestEnv(smerdReq, params.env)
	vervonomicon.BindEnvironmentNetwork(smerdReq)

	return descriptor, smerdReq, nil
}

func obsBackendPlain(spec obsBackendSpec) []*velez_api.FileConfig {
	switch spec.engine {
	case domain.ObservabilityEngineLoki:
		return lokiConfigPlain()
	case domain.ObservabilityEngineTempo:
		return tempoConfigPlain()
	default:
		return nil
	}
}

func obsRequestViewOf(p TaskContext) obsRequestView {
	switch v := p.(type) {
	case *velez_api.CreateGrafanaInstanceTaskPayload:
		return v.GetRequest()
	case *velez_api.CreateLokiInstanceTaskPayload:
		return v.GetRequest()
	case *velez_api.CreateVictoriaMetricsInstanceTaskPayload:
		return v.GetRequest()
	case *velez_api.CreateTempoInstanceTaskPayload:
		return v.GetRequest()
	default:
		return nil
	}
}

func obsRequestPublish(r obsRequestView, defaultPublish bool) bool {
	switch req := r.(type) {
	case *velez_api.CreateGrafanaInstance_Request:
		if req == nil || req.IsPortPublished == nil {
			return defaultPublish
		}

		return req.GetIsPortPublished()
	case *velez_api.CreateLokiInstance_Request:
		if req == nil || req.IsPortPublished == nil {
			return defaultPublish
		}

		return req.GetIsPortPublished()
	case *velez_api.CreateVictoriaMetricsInstance_Request:
		if req == nil || req.IsPortPublished == nil {
			return defaultPublish
		}

		return req.GetIsPortPublished()
	case *velez_api.CreateTempoInstance_Request:
		if req == nil || req.IsPortPublished == nil {
			return defaultPublish
		}

		return req.GetIsPortPublished()
	default:
		return defaultPublish
	}
}

func obsExposedPort(p TaskContext) *uint32 {
	switch v := p.(type) {
	case *velez_api.CreateGrafanaInstanceTaskPayload:
		return v.ExposedPort
	case *velez_api.CreateLokiInstanceTaskPayload:
		return v.ExposedPort
	case *velez_api.CreateVictoriaMetricsInstanceTaskPayload:
		return v.ExposedPort
	case *velez_api.CreateTempoInstanceTaskPayload:
		return v.ExposedPort
	default:
		return nil
	}
}

func obsSetExposedPort(p TaskContext, port *uint32) {
	switch v := p.(type) {
	case *velez_api.CreateGrafanaInstanceTaskPayload:
		v.ExposedPort = port
	case *velez_api.CreateLokiInstanceTaskPayload:
		v.ExposedPort = port
	case *velez_api.CreateVictoriaMetricsInstanceTaskPayload:
		v.ExposedPort = port
	case *velez_api.CreateTempoInstanceTaskPayload:
		v.ExposedPort = port
	}
}

func obsReservationID(p TaskContext) string {
	switch v := p.(type) {
	case *velez_api.CreateGrafanaInstanceTaskPayload:
		return v.GetPortReservationId()
	case *velez_api.CreateLokiInstanceTaskPayload:
		return v.GetPortReservationId()
	case *velez_api.CreateVictoriaMetricsInstanceTaskPayload:
		return v.GetPortReservationId()
	case *velez_api.CreateTempoInstanceTaskPayload:
		return v.GetPortReservationId()
	default:
		return ""
	}
}

func obsSetReservationID(p TaskContext, id string) {
	switch v := p.(type) {
	case *velez_api.CreateGrafanaInstanceTaskPayload:
		v.PortReservationId = id
	case *velez_api.CreateLokiInstanceTaskPayload:
		v.PortReservationId = id
	case *velez_api.CreateVictoriaMetricsInstanceTaskPayload:
		v.PortReservationId = id
	case *velez_api.CreateTempoInstanceTaskPayload:
		v.PortReservationId = id
	}
}

func obsBaselineAccessorOf(p TaskContext) *obsBaselineField {
	switch v := p.(type) {
	case *velez_api.CreateGrafanaInstanceTaskPayload:
		return &obsBaselineField{
			get: func() *int64 { return v.DeployBaselineTaskId },
			set: func(id *int64) { v.DeployBaselineTaskId = id },
		}
	case *velez_api.CreateLokiInstanceTaskPayload:
		return &obsBaselineField{
			get: func() *int64 { return v.DeployBaselineTaskId },
			set: func(id *int64) { v.DeployBaselineTaskId = id },
		}
	case *velez_api.CreateVictoriaMetricsInstanceTaskPayload:
		return &obsBaselineField{
			get: func() *int64 { return v.DeployBaselineTaskId },
			set: func(id *int64) { v.DeployBaselineTaskId = id },
		}
	case *velez_api.CreateTempoInstanceTaskPayload:
		return &obsBaselineField{
			get: func() *int64 { return v.DeployBaselineTaskId },
			set: func(id *int64) { v.DeployBaselineTaskId = id },
		}
	default:
		return nil
	}
}

func isRootObsBackendContainer(summary container.Summary, spec obsBackendSpec, serviceName string) bool {
	return summary.Labels[labels.VervServiceLabel] == serviceName &&
		summary.Labels[spec.markerLabel] != "" &&
		summary.Labels[labels.Sidecar] != obsLabelTrue
}

func findRootObsBackendSummary(
	ctx context.Context, rt container_runtime.ContainerRuntime, spec obsBackendSpec, serviceName string,
) (container.Summary, bool, error) {
	listReq := &velez_api.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: serviceName},
	}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return container.Summary{}, false, rerrors.Wrap(err, "error listing backend containers by exact service label")
	}

	for _, summary := range summaries {
		if isRootObsBackendContainer(summary, spec, serviceName) {
			return summary, true, nil
		}
	}

	return container.Summary{}, false, nil
}

func containerHTTPBaseURL(
	rt container_runtime.ContainerRuntime, info container.InspectResponse, port int,
) (string, error) {
	if info.NetworkSettings != nil {
		addr, err := rt.ContainerAddress(info, port)
		if err == nil && addr != "" {
			return "http://" + addr, nil
		}

		portKey := natPortKey(port)
		for p, bindings := range info.NetworkSettings.Ports {
			if string(p) != portKey {
				continue
			}

			for _, b := range bindings {
				if b.HostPort != "" {
					return "http://" + net.JoinHostPort(obsDefaultEnvHTTPHost, b.HostPort), nil
				}
			}
		}
	}

	return "", rerrors.Wrap(user_errors.ErrContainerPortNotPublished)
}

func natPortKey(port int) string {
	return strconv.Itoa(port) + obsTCPPortSuffix
}

func obsHTTPGet(
	ctx context.Context, client *http.Client, url, username, password string,
) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "error building http request")
	}

	if username != "" || password != "" {
		req.SetBasicAuth(username, password)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, rerrors.Wrap(err, "error performing http request")
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, obsMaxHTTPBodyBytes))
	if err != nil {
		return resp.StatusCode, nil, rerrors.Wrap(err, "error reading http response body")
	}

	return resp.StatusCode, body, nil
}

func obsContainerReadyOnce(
	ctx context.Context, client *http.Client, rt container_runtime.ContainerRuntime,
	spec obsBackendSpec, serviceName string,
) bool {
	baseURL, healthy, err := obsContainerBaseURLAndState(ctx, rt, spec, serviceName)
	if err != nil || !healthy {
		return false
	}

	if baseURL == "" {
		return true
	}

	code, _, err := obsHTTPGet(ctx, client, baseURL+spec.readyPath, "", "")
	if err != nil {
		return false
	}

	return code == http.StatusOK
}

func waitForObsHTTPReady(
	ctx context.Context, rt container_runtime.ContainerRuntime, spec obsBackendSpec, serviceName string,
) error {
	waitCtx, cancel := context.WithTimeout(ctx, obsHTTPReadyTimeout)
	defer cancel()

	client := &http.Client{Timeout: obsHTTPClientTimeout}

	for {
		if obsContainerReadyOnce(waitCtx, client, rt, spec, serviceName) {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrObservabilityInstanceNotReady, serviceName)
		case <-time.After(obsHTTPPollInterval):
		}
	}
}

func obsContainerBaseURLAndState(
	ctx context.Context, rt container_runtime.ContainerRuntime, spec obsBackendSpec, serviceName string,
) (string, bool, error) {
	summary, found, err := findRootObsBackendSummary(ctx, rt, spec, serviceName)
	if err != nil {
		return "", false, rerrors.Wrap(err)
	}

	if !found {
		return "", false, nil
	}

	info, ok, err := rt.InspectAny(ctx, summary.ID)
	if err != nil || !ok {
		if err != nil {
			return "", false, rerrors.Wrap(err, "error inspecting backend container")
		}

		return "", false, nil
	}

	baseURL, err := containerHTTPBaseURL(rt, info, spec.port)
	if err != nil {
		return "", containerStateHealthy(info), nil //nolint:nilerr // HTTP healthcheck state already verified above.
	}

	return baseURL, containerStateHealthy(info), nil
}

func containerStateHealthy(info container.InspectResponse) bool {
	if info.State == nil || info.State.Status != dockerContainerStatusRunning {
		return false
	}

	return info.State.Health == nil || info.State.Health.Status == container.Healthy
}
