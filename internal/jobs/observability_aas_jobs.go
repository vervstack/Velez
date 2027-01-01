package jobs

import (
	"strings"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	CreateGrafanaInstanceAction         = "create_grafana_instance"
	DropGrafanaInstanceAction           = "drop_grafana_instance"
	CreateLokiInstanceAction            = "create_loki_instance"
	DropLokiInstanceAction              = "drop_loki_instance"
	CreateVictoriaMetricsInstanceAction = "create_victoriametrics_instance"
	DropVictoriaMetricsInstanceAction   = "drop_victoriametrics_instance"
	CreateTempoInstanceAction           = "create_tempo_instance"
	DropTempoInstanceAction             = "drop_tempo_instance"
	obsStepBindOwner                    = "bind_owner_service"
)

type ObservabilityAASJobsDeps struct {
	Nodes           node_clients.NodeClients
	Storage         storage.Storage
	Secrets         secrets.Store
	VervServices    service.VervServicesService
	ConfigResolver  service.ServiceConfigResolver
	Engine          Engine
	RuntimeResolver container_runtime.RuntimeResolver
	AddressBook     service.AddressBook
	Provisioning    service.ProvisioningService
}

type backendObsCreateHandler struct {
	action string
	spec   obsBackendSpec
	deps   ObservabilityAASJobsDeps
	newCtx func() TaskContext
}

func newCreateObsHandler(
	action string, spec obsBackendSpec, deps ObservabilityAASJobsDeps, newCtx func() TaskContext,
) TaskHandler {
	return &backendObsCreateHandler{action: action, spec: spec, deps: deps, newCtx: newCtx}
}

func NewCreateGrafanaInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newCreateObsHandler(
		CreateGrafanaInstanceAction, grafanaObsSpec, deps,
		func() TaskContext { return &velez_api.CreateGrafanaInstanceTaskPayload{} },
	)
}

func NewDropGrafanaInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newDropObsHandler(
		DropGrafanaInstanceAction, grafanaObsSpec, deps,
		func() TaskContext { return &velez_api.DropGrafanaInstanceTaskPayload{} },
	)
}

func NewCreateLokiInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newCreateObsHandler(
		CreateLokiInstanceAction, lokiObsSpec, deps,
		func() TaskContext { return &velez_api.CreateLokiInstanceTaskPayload{} },
	)
}

func NewDropLokiInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newDropObsHandler(
		DropLokiInstanceAction, lokiObsSpec, deps,
		func() TaskContext { return &velez_api.DropLokiInstanceTaskPayload{} },
	)
}

func NewCreateVictoriaMetricsInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newCreateObsHandler(
		CreateVictoriaMetricsInstanceAction, victoriaMetricsObsSpec, deps,
		func() TaskContext { return &velez_api.CreateVictoriaMetricsInstanceTaskPayload{} },
	)
}

func NewDropVictoriaMetricsInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newDropObsHandler(
		DropVictoriaMetricsInstanceAction, victoriaMetricsObsSpec, deps,
		func() TaskContext { return &velez_api.DropVictoriaMetricsInstanceTaskPayload{} },
	)
}

func NewCreateTempoInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newCreateObsHandler(
		CreateTempoInstanceAction, tempoObsSpec, deps,
		func() TaskContext { return &velez_api.CreateTempoInstanceTaskPayload{} },
	)
}

func NewDropTempoInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return newDropObsHandler(
		DropTempoInstanceAction, tempoObsSpec, deps,
		func() TaskContext { return &velez_api.DropTempoInstanceTaskPayload{} },
	)
}

func (h *backendObsCreateHandler) Action() string { return h.action }

func (h *backendObsCreateHandler) NewContext() TaskContext { return h.newCtx() }

func (h *backendObsCreateHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	r := obsRequestViewOf(taskCtx)
	if r == nil {
		panic("observability create: mismatched task context")
	}

	if h.spec.engine == domain.ObservabilityEngineGrafana {
		p, ok := taskCtx.(*velez_api.CreateGrafanaInstanceTaskPayload)
		if !ok {
			panic("create_grafana_instance: mismatched task context")
		}

		return h.buildGrafanaJobs(p)
	}

	bare, err := h.spec.bareNameOf(r.GetName())
	if err != nil {
		bare = strings.TrimPrefix(r.GetName(), h.spec.prefix)
	}

	serviceName := h.spec.prefix + bare
	envName := obsCreateEnvName()
	publish := obsRequestPublish(r, h.spec.defaultPublish)

	result := []NamedJob{
		{Name: "resolve_" + h.spec.engine + "_ports", Job: &resolveObsPortsJob{
			manager: h.portManager(), payload: taskCtx, spec: h.spec,
			envName: envName, serviceName: serviceName,
		}},
		{Name: "deploy_" + h.spec.engine, Job: &deployObsBackendJob{
			deps: h.deps, spec: h.spec, serviceName: serviceName, bareName: bare,
			envName: envName, box: r.GetBox(), publish: publish, payload: taskCtx,
		}},
		{Name: "wait_" + h.spec.engine + "_deploy", Job: &waitObsBackendDeployJob{
			deps: h.deps, spec: h.spec, serviceName: serviceName, envName: envName, payload: taskCtx,
		}},
	}

	ownerName := strings.TrimSpace(r.GetOwnerService())
	if ownerName != "" {
		bind := &bindObsOwnerJob{
			storage:      h.deps.Storage,
			ownerService: ownerName,
			resourceName: serviceName,
			resourceType: h.spec.engine,
		}

		result = append(result, NamedJob{Name: obsStepBindOwner, Job: bind})
	}

	return append(result, NamedJob{
		Name: stepSyncAddresses,
		Job:  &syncObsAddressesJob{addressBook: h.deps.AddressBook, serviceName: serviceName},
	})
}

func (h *backendObsCreateHandler) buildGrafanaJobs(p *velez_api.CreateGrafanaInstanceTaskPayload) []NamedJob {
	r := p.GetRequest()

	bare, err := domain.GrafanaBareName(r.GetName())
	if err != nil {
		bare = strings.TrimPrefix(r.GetName(), labels.GrafanaNamePrefix)
	}

	serviceName := labels.GrafanaNamePrefix + bare
	envName := obsCreateEnvName()
	publish := obsRequestPublish(r, grafanaObsSpec.defaultPublish)
	baselines := make(map[string]int64, grafanaMaxDatasources)

	result := []NamedJob{
		{Name: "plan_grafana_stack", Job: &planGrafanaStackJob{payload: p}},
		{Name: "ensure_grafana_secret", Job: &ensureObsGrafanaSecretJob{store: h.deps.Secrets, bareName: bare}},
		{Name: "resolve_grafana_ports", Job: &resolveObsPortsJob{
			manager: h.portManager(), payload: p, spec: grafanaObsSpec,
			envName: envName, serviceName: serviceName,
		}},
	}

	result = append(result, h.grafanaCompanionJobs(p, bare, envName, baselines)...)

	result = append(result, []NamedJob{
		{Name: "deploy_grafana", Job: &deployObsBackendJob{
			deps: h.deps, spec: grafanaObsSpec, serviceName: serviceName, bareName: bare,
			envName: envName, box: r.GetBox(), publish: publish, payload: p, grafanaPayload: p,
		}},
		{Name: "wait_grafana_deploy", Job: &waitGrafanaInstanceJob{
			deps: h.deps, envName: envName, serviceName: serviceName, payload: p,
		}},
	}...)

	ownerName := strings.TrimSpace(r.GetOwnerService())
	if ownerName != "" {
		bind := &bindObsOwnerJob{
			storage:      h.deps.Storage,
			ownerService: ownerName,
			resourceName: serviceName,
			resourceType: grafanaObsSpec.engine,
		}

		result = append(result, NamedJob{Name: obsStepBindOwner, Job: bind})
	}

	result = append(result, []NamedJob{
		{Name: "sync_plugin_links", Job: &syncGrafanaPluginLinksJob{storage: h.deps.Storage, payload: p}},
		{Name: stepSyncAddresses, Job: &syncObsAddressesJob{addressBook: h.deps.AddressBook, serviceName: serviceName}},
		{Name: "enqueue_observability_apply", Job: &enqueueObservabilityApplyJob{engine: h.deps.Engine, payload: p}},
	}...)

	return result
}

func (h *backendObsCreateHandler) grafanaCompanionJobs(
	p *velez_api.CreateGrafanaInstanceTaskPayload, grafanaBare, envName string, baselines map[string]int64,
) []NamedJob {
	r := p.GetRequest()
	out := make([]NamedJob, 0, grafanaMaxCompanionJobs)

	type comp struct {
		spec     obsBackendSpec
		enabled  bool
		existing string
		prefix   string
	}

	comps := []comp{
		{spec: lokiObsSpec, enabled: r.GetIncludeLoki() || p.GetLokiServiceName() != "",
			existing: p.GetLokiServiceName(), prefix: labels.LokiNamePrefix},
		{spec: victoriaMetricsObsSpec, enabled: r.GetIncludeVictoriaMetrics() || p.GetVmServiceName() != "",
			existing: p.GetVmServiceName(), prefix: labels.VictoriaMetricsNamePrefix},
		{spec: tempoObsSpec, enabled: r.GetIncludeTempo() || p.GetTempoServiceName() != "",
			existing: p.GetTempoServiceName(), prefix: labels.TempoNamePrefix},
	}

	for _, c := range comps {
		if !c.enabled {
			continue
		}

		svcName := c.existing
		if svcName == "" {
			svcName = c.prefix + grafanaBare
		}

		out = append(out,
			NamedJob{Name: "deploy_" + c.spec.engine + "_companion", Job: &deployObsBackendJob{
				deps: h.deps, spec: c.spec, serviceName: svcName,
				bareName: strings.TrimPrefix(svcName, c.spec.prefix),
				envName:  envName, box: r.GetBox(), publish: false,
				baselines: baselines,
			}},
			NamedJob{Name: "wait_" + c.spec.engine + "_companion", Job: &waitObsBackendDeployJob{
				deps: h.deps, spec: c.spec, serviceName: svcName, envName: envName,
				baselines: baselines,
			}},
		)
	}

	return out
}

func (h *backendObsCreateHandler) portManager() ports.PortManager {
	if h.deps.Nodes == nil {
		return nil
	}

	return h.deps.Nodes.PortManager()
}
