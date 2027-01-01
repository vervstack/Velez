package observability

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	applyAlloyEntityID = "observability_config_apply"
)

type Deps struct {
	Storage         storage.Storage
	VervServices    service.VervServicesService
	Secrets         secrets.Store
	JobsEngine      jobs.Engine
	RuntimeResolver container_runtime.RuntimeResolver
	Docker          node_clients.Docker
	NodeClients     node_clients.NodeClients
	ClusterClients  cluster_clients.ClusterClients
	AddressBook     service.AddressBook
	ConfigResolver  service.ServiceConfigResolver
	Grafana         service.GrafanaService
	Loki            service.LokiService
	VictoriaMetrics service.VictoriaMetricsService
	Tempo           service.TempoService
	Postgres        service.PostgresService
	IsCluster       func() bool

	ObsStorage     storage.ObservabilityStorage
	ScrapeInterval string
}

type Plugin struct {
	deps Deps
}

func NewPlugin(deps Deps) *Plugin {
	return &Plugin{deps: deps}
}

func (p *Plugin) GetConfig(ctx context.Context) (*velez_api.ObservabilityConfig, error) {
	store, err := p.obsStorage()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	cfg, err := store.GetConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading observability config")
	}

	return configToProto(cfg), nil
}

func (p *Plugin) UpdateConfig(
	ctx context.Context, req *velez_api.UpdateObservabilityConfig_Request,
) (*velez_api.UpdateObservabilityConfig_Response, error) {
	store, err := p.obsStorage()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if req.GetConfig() == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityConfigRequired)
	}

	incoming := configFromProto(req.GetConfig())

	normalized, err := normalizeConfigForSave(incoming)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	saved, err := store.SaveConfig(ctx, normalized)
	if err != nil {
		return nil, rerrors.Wrap(err, "error saving observability config")
	}

	if p.deps.JobsEngine != nil {
		payload := &velez_api.ApplyObservabilityConfigTaskPayload{Force: true}

		_, err = p.deps.JobsEngine.Enqueue(ctx, applyAlloyEntityID, jobs.ApplyObservabilityConfigAction, payload)
		if err != nil {
			return nil, rerrors.Wrap(err, "observability config was saved, but enqueueing Alloy apply task failed")
		}
	}

	return &velez_api.UpdateObservabilityConfig_Response{
		Config:   configToProto(saved),
		EntityId: applyAlloyEntityID,
		Action:   jobs.ApplyObservabilityConfigAction,
	}, nil
}

func (p *Plugin) SetPostgresMetricsExporter(
	ctx context.Context, req *velez_api.SetPostgresMetricsExporter_Request,
) (*velez_api.SetPostgresMetricsExporter_Response, error) {
	rawName := strings.TrimSpace(req.GetPostgresServiceName())
	if rawName == "" {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityPostgresRequired)
	}

	if p.deps.JobsEngine == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityJobsEngineUnavailable)
	}

	pgName := pgFullServiceName(rawName)
	payload := &velez_api.SetPgMetricsExporterTaskPayload{
		PostgresServiceName: pgName,
		Enabled:             req.GetEnabled(),
	}

	task, err := p.deps.JobsEngine.EnqueueReplacing(ctx, pgName, jobs.SetPgMetricsExporterAction, payload)
	if err != nil {
		return nil, rerrors.Wrap(err, "error enqueueing set pg metrics exporter task")
	}

	return &velez_api.SetPostgresMetricsExporter_Response{
		EntityId: task.EntityID,
		Action:   jobs.SetPgMetricsExporterAction,
	}, nil
}

func (p *Plugin) obsStorage() (storage.ObservabilityStorage, error) {
	if p.deps.ObsStorage != nil {
		return p.deps.ObsStorage, nil
	}

	store := storage.ObservabilityOf(p.deps.Storage)
	if store == nil {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityStorageUnavailable)
	}

	return store, nil
}

func pgFullServiceName(name string) string {
	return labels.PgaasNamePrefix + strings.TrimPrefix(strings.TrimSpace(name), labels.PgaasNamePrefix)
}

func isLinkLinked(link domain.ObservabilityToolLink) bool {
	switch link.Source {
	case domain.ToolLinkSourceInstance:
		return link.ServiceName != ""
	case domain.ToolLinkSourceExternal:
		return link.ExternalURL != ""
	default:
		return false
	}
}
