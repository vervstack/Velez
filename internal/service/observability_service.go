package service

import (
	"context"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

// GrafanaService - Grafana-as-a-Service. List responses never carry passwords.
type GrafanaService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateGrafanaInstance_Request,
	) (*velez_api.CreateGrafanaInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListGrafanaInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropGrafanaInstance_Response, error)
	GetInstanceCredentials(
		ctx context.Context, name string,
	) (*velez_api.GetGrafanaInstanceCredentials_Response, error)
}

type LokiService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateLokiInstance_Request,
	) (*velez_api.CreateLokiInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListLokiInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropLokiInstance_Response, error)
	GetInstanceCredentials(
		ctx context.Context, name string,
	) (*velez_api.GetLokiInstanceCredentials_Response, error)
}

type VictoriaMetricsService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateVictoriaMetricsInstance_Request,
	) (*velez_api.CreateVictoriaMetricsInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListVictoriaMetricsInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropVictoriaMetricsInstance_Response, error)
	GetInstanceCredentials(
		ctx context.Context, name string,
	) (*velez_api.GetVictoriaMetricsInstanceCredentials_Response, error)
}

type TempoService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateTempoInstance_Request,
	) (*velez_api.CreateTempoInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListTempoInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropTempoInstance_Response, error)
	GetInstanceCredentials(
		ctx context.Context, name string,
	) (*velez_api.GetTempoInstanceCredentials_Response, error)
}

// ObservabilityPluginService - settings, links, templates and scrape policy of
// the Velez Grafana plugin, shared by single-node and cluster modes.
type ObservabilityPluginService interface {
	GetConfig(ctx context.Context) (*velez_api.ObservabilityConfig, error)
	UpdateConfig(
		ctx context.Context, req *velez_api.UpdateObservabilityConfig_Request,
	) (*velez_api.UpdateObservabilityConfig_Response, error)
	PingTarget(
		ctx context.Context, req *velez_api.PingObservabilityTarget_Request,
	) (*velez_api.PingObservabilityTarget_Response, error)
	GetServiceObservability(ctx context.Context, serviceKey string) (*velez_api.ServiceObservability, error)
	UpdateServiceObservability(
		ctx context.Context, req *velez_api.UpdateServiceObservability_Request,
	) (*velez_api.UpdateServiceObservability_Response, error)
	SetPostgresMetricsExporter(
		ctx context.Context, req *velez_api.SetPostgresMetricsExporter_Request,
	) (*velez_api.SetPostgresMetricsExporter_Response, error)
}
