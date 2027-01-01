package app

import (
	"context"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/service_manager/observability"
	"go.vervstack.ru/Velez/internal/service/service_manager/observabilityaas"
	"go.vervstack.ru/Velez/internal/transport"
	"go.vervstack.ru/Velez/internal/transport/grafana_api_impl"
	"go.vervstack.ru/Velez/internal/transport/loki_api_impl"
	"go.vervstack.ru/Velez/internal/transport/observability_api_impl"
	"go.vervstack.ru/Velez/internal/transport/tempo_api_impl"
	"go.vervstack.ru/Velez/internal/transport/victoria_metrics_api_impl"
)

type observabilityBundle struct {
	impls []transport.GrpcImpl
}

func (c *Custom) initDmsAndObservability(
	ctx context.Context, runtimeResolver container_runtime.RuntimeResolver, registry *jobs.Registry,
) {
	c.initDmsService()
	c.initObservability(ctx, runtimeResolver, registry)
}

func (c *Custom) initObservability(
	ctx context.Context, runtimeResolver container_runtime.RuntimeResolver, registry *jobs.Registry,
) {
	aasDeps := observabilityaas.Deps{
		Storage:         c.Services.StorageContainer(),
		VervServices:    c.Services.VervServices(),
		Secrets:         c.Services.Secrets(),
		JobsEngine:      c.JobsEngine,
		RuntimeResolver: runtimeResolver,
		Docker:          c.NodeClients.Docker(),
		Provisioning:    c.Services.Provisioning(),
		AddressBook:     c.Services.AddressBook(),
		ConfigResolver:  c.Services.ConfigResolver(),
	}

	grafanaSvc := observabilityaas.NewGrafana(aasDeps)
	lokiSvc := observabilityaas.NewLoki(aasDeps)
	vmSvc := observabilityaas.NewVictoriaMetrics(aasDeps)
	tempoSvc := observabilityaas.NewTempo(aasDeps)

	jobsDeps := jobs.ObservabilityAASJobsDeps{
		Nodes:           c.NodeClients,
		Storage:         c.Services.StorageContainer(),
		Secrets:         c.Services.Secrets(),
		VervServices:    c.Services.VervServices(),
		ConfigResolver:  c.Services.ConfigResolver(),
		Engine:          c.JobsEngine,
		RuntimeResolver: runtimeResolver,
		AddressBook:     c.Services.AddressBook(),
		Provisioning:    c.Services.Provisioning(),
	}

	registry.Register(jobs.NewCreateGrafanaInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropGrafanaInstanceHandler(jobsDeps))
	registry.Register(jobs.NewCreateLokiInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropLokiInstanceHandler(jobsDeps))
	registry.Register(jobs.NewCreateVictoriaMetricsInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropVictoriaMetricsInstanceHandler(jobsDeps))
	registry.Register(jobs.NewCreateTempoInstanceHandler(jobsDeps))
	registry.Register(jobs.NewDropTempoInstanceHandler(jobsDeps))

	pluginSvc := observability.NewPlugin(observability.Deps{
		Storage:         c.Services.StorageContainer(),
		VervServices:    c.Services.VervServices(),
		Secrets:         c.Services.Secrets(),
		JobsEngine:      c.JobsEngine,
		RuntimeResolver: runtimeResolver,
		Docker:          c.NodeClients.Docker(),
		NodeClients:     c.NodeClients,
		ClusterClients:  c.ClusterClients,
		AddressBook:     c.Services.AddressBook(),
		ConfigResolver:  c.Services.ConfigResolver(),
		Grafana:         grafanaSvc,
		Loki:            lokiSvc,
		VictoriaMetrics: vmSvc,
		Tempo:           tempoSvc,
		Postgres:        c.Services.Postgres(),
		IsCluster:       c.ClusterClients.StateManager().IsClusterMode,
	})

	registry.Register(jobs.NewApplyObservabilityConfigHandler(pluginSvc.ApplyAlloy))
	registry.Register(jobs.NewSetPgMetricsExporterHandler(pluginSvc.ApplyPgMetrics))

	c.observabilityBundle = &observabilityBundle{
		impls: []transport.GrpcImpl{
			grafana_api_impl.New(grafanaSvc),
			loki_api_impl.New(lokiSvc),
			victoria_metrics_api_impl.New(vmSvc),
			tempo_api_impl.New(tempoSvc),
			observability_api_impl.New(pluginSvc),
		},
	}
}

func (c *Custom) addObservabilityTransports(ctx context.Context) {
	if c.observabilityBundle == nil || len(c.observabilityBundle.impls) == 0 {
		return
	}

	c.serverManager.AddImplementation(ctx, c.observabilityBundle.impls...)
}
