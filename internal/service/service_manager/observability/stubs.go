package observability

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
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
	IsCluster       func() bool
}

type Plugin struct{}

func NewPlugin(deps Deps) *Plugin { return &Plugin{} }

func (p *Plugin) GetConfig(context.Context) (*velez_api.ObservabilityConfig, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (p *Plugin) UpdateConfig(
	context.Context, *velez_api.UpdateObservabilityConfig_Request,
) (*velez_api.UpdateObservabilityConfig_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (p *Plugin) PingTarget(
	context.Context, *velez_api.PingObservabilityTarget_Request,
) (*velez_api.PingObservabilityTarget_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (p *Plugin) GetServiceObservability(context.Context, string) (*velez_api.ServiceObservability, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (p *Plugin) UpdateServiceObservability(
	context.Context, *velez_api.UpdateServiceObservability_Request,
) (*velez_api.UpdateServiceObservability_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (p *Plugin) SetPostgresMetricsExporter(
	context.Context, *velez_api.SetPostgresMetricsExporter_Request,
) (*velez_api.SetPostgresMetricsExporter_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

// ApplyAlloy re-renders config on target nodes and hot-reloads Velez Alloy.
func (p *Plugin) ApplyAlloy(context.Context, bool) error {
	return rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

// ApplyPgMetrics adds/removes postgres_exporter for a Postgres AAS service.
func (p *Plugin) ApplyPgMetrics(context.Context, string, bool) error {
	return rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}
