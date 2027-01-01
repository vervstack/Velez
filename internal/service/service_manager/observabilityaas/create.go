package observabilityaas

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (s *GrafanaService) CreateInstance(
	ctx context.Context, req *velez_api.CreateGrafanaInstance_Request,
) (*velez_api.CreateGrafanaInstance_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInstanceRequestRequired)
	}

	serviceName, err := s.core.runCreate(
		ctx, req.GetName(), req.IsPortPublished, req.Port, jobs.CreateGrafanaInstanceAction,
		func(bare string, pub *bool) (any, error) {
			return buildGrafanaCreatePayload(ctx, s.core.deps.Storage, req, bare, pub)
		},
	)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.CreateGrafanaInstance_Response{EntityId: serviceName, Action: jobs.CreateGrafanaInstanceAction}

	return out, nil
}

func (s *LokiService) CreateInstance(
	ctx context.Context, req *velez_api.CreateLokiInstance_Request,
) (*velez_api.CreateLokiInstance_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInstanceRequestRequired)
	}

	serviceName, err := s.core.runCreate(
		ctx, req.GetName(), req.IsPortPublished, req.Port, jobs.CreateLokiInstanceAction,
		func(bare string, pub *bool) (any, error) {
			return buildLokiCreatePayload(req, bare, pub)
		},
	)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.CreateLokiInstance_Response{EntityId: serviceName, Action: jobs.CreateLokiInstanceAction}

	return out, nil
}

func (s *VictoriaMetricsService) CreateInstance(
	ctx context.Context, req *velez_api.CreateVictoriaMetricsInstance_Request,
) (*velez_api.CreateVictoriaMetricsInstance_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInstanceRequestRequired)
	}

	serviceName, err := s.core.runCreate(
		ctx, req.GetName(), req.IsPortPublished, req.Port, jobs.CreateVictoriaMetricsInstanceAction,
		func(bare string, pub *bool) (any, error) {
			return buildVictoriaMetricsCreatePayload(req, bare, pub)
		},
	)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.CreateVictoriaMetricsInstance_Response{
		EntityId: serviceName,
		Action:   jobs.CreateVictoriaMetricsInstanceAction,
	}

	return out, nil
}

func (s *TempoService) CreateInstance(
	ctx context.Context, req *velez_api.CreateTempoInstance_Request,
) (*velez_api.CreateTempoInstance_Response, error) {
	if req == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityInstanceRequestRequired)
	}

	serviceName, err := s.core.runCreate(
		ctx, req.GetName(), req.IsPortPublished, req.Port, jobs.CreateTempoInstanceAction,
		func(bare string, pub *bool) (any, error) {
			return buildTempoCreatePayload(req, bare, pub)
		},
	)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &velez_api.CreateTempoInstance_Response{EntityId: serviceName, Action: jobs.CreateTempoInstanceAction}

	return out, nil
}

func (c *backendCore) runCreate(
	ctx context.Context,
	rawName string,
	isPublished *bool,
	port *uint32,
	action string,
	buildPayload func(bare string, pub *bool) (any, error),
) (string, error) {
	bare, serviceName, publish, err := c.validateCreate(rawName, isPublished, port)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = c.ensureNameFree(ctx, serviceName)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	payload, err := buildPayload(bare, &publish)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	err = c.enqueueTask(ctx, serviceName, action, payload)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return serviceName, nil
}

func (c *backendCore) validateCreate(name string, isPublished *bool, port *uint32) (
	bare, serviceName string, publish bool, err error,
) {
	bare, err = c.spec.bareNameOf(name)
	if err != nil {
		return "", "", false, rerrors.Wrap(err)
	}

	err = user_errors.ValidatePublishedPort(isPublished, port)
	if err != nil {
		return "", "", false, rerrors.Wrap(err)
	}

	publish = c.spec.defaultPublish
	if isPublished != nil {
		publish = *isPublished
	}

	serviceName = c.spec.prefix + bare

	return bare, serviceName, publish, nil
}

func (c *backendCore) ensureNameFree(ctx context.Context, serviceName string) error {
	rt, err := c.deps.RuntimeResolver.Runtime(ctx, environments.DefaultEnvironmentName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: serviceName},
	}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return rerrors.Wrap(err, "error listing containers for name collision check")
	}

	for _, summary := range summaries {
		if summary.Labels[labels.VervServiceLabel] == serviceName && summary.Labels[labels.Sidecar] != labelTrue {
			return rerrors.Wrap(user_errors.ErrObservabilityInstanceAlreadyExists)
		}
	}

	return nil
}

func (c *backendCore) enqueueTask(ctx context.Context, entityID, action string, payload any) error {
	if c.deps.JobsEngine == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	_, err := c.deps.JobsEngine.EnqueueReplacing(ctx, entityID, action, payload)
	if err != nil {
		return rerrors.Wrap(err, "error enqueuing "+action+" task")
	}

	return nil
}

func buildGrafanaCreatePayload(
	ctx context.Context,
	store storage.Storage,
	req *velez_api.CreateGrafanaInstance_Request,
	bare string,
	pub *bool,
) (any, error) {
	linkPlugin, err := grafanaLinkPluginFlag(ctx, store, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	reqCopy, err := cloneObsRequest(req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	reqCopy.Name = bare
	reqCopy.IsPortPublished = pub

	payload := &velez_api.CreateGrafanaInstanceTaskPayload{
		Request:    reqCopy,
		LinkPlugin: linkPlugin,
	}

	if req.GetIncludeLoki() {
		payload.LokiServiceName = labels.LokiNamePrefix + bare
	}

	if req.GetIncludeVictoriaMetrics() {
		payload.VmServiceName = labels.VictoriaMetricsNamePrefix + bare
	}

	if req.GetIncludeTempo() {
		payload.TempoServiceName = labels.TempoNamePrefix + bare
	}

	return payload, nil
}

func buildLokiCreatePayload(req *velez_api.CreateLokiInstance_Request, bare string, pub *bool) (any, error) {
	reqCopy, err := cloneObsRequest(req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	reqCopy.Name = bare
	reqCopy.IsPortPublished = pub

	payload := &velez_api.CreateLokiInstanceTaskPayload{Request: reqCopy}

	return payload, nil
}

func buildVictoriaMetricsCreatePayload(
	req *velez_api.CreateVictoriaMetricsInstance_Request, bare string, pub *bool,
) (any, error) {
	reqCopy, err := cloneObsRequest(req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	reqCopy.Name = bare
	reqCopy.IsPortPublished = pub

	payload := &velez_api.CreateVictoriaMetricsInstanceTaskPayload{Request: reqCopy}

	return payload, nil
}

func buildTempoCreatePayload(req *velez_api.CreateTempoInstance_Request, bare string, pub *bool) (any, error) {
	reqCopy, err := cloneObsRequest(req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	reqCopy.Name = bare
	reqCopy.IsPortPublished = pub

	payload := &velez_api.CreateTempoInstanceTaskPayload{Request: reqCopy}

	return payload, nil
}

func cloneObsRequest[ReqT proto.Message](req ReqT) (ReqT, error) {
	var zero ReqT

	cloned, ok := proto.Clone(req).(ReqT)
	if !ok {
		return zero, rerrors.Wrap(user_errors.ErrObservabilityInstanceRequestRequired)
	}

	return cloned, nil
}

func grafanaLinkPluginFlag(
	ctx context.Context, store storage.Storage, req *velez_api.CreateGrafanaInstance_Request,
) (bool, error) {
	if req.GetIncludeLoki() || req.GetIncludeVictoriaMetrics() || req.GetIncludeTempo() || req.GetIncludeAlloy() {
		return true, nil
	}

	obsStorage := storage.ObservabilityOf(store)
	if obsStorage == nil {
		return false, nil
	}

	cfg, err := obsStorage.GetConfig(ctx)
	if err != nil {
		return false, rerrors.Wrap(err, "error reading observability config")
	}

	return strings.TrimSpace(cfg.GrafanaLink.Source) == "", nil
}
