package jobs

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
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
	ApplyObservabilityConfigAction      = "apply_observability_config"
	SetPgMetricsExporterAction          = "set_pg_metrics_exporter"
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

func (h *stubObsHandler) Action() string          { return h.action }
func (h *stubObsHandler) NewContext() TaskContext { return h.payload() }
func (h *stubObsHandler) BuildJobs(TaskContext) []NamedJob {
	return []NamedJob{{Name: "unimplemented", Job: stubObsJob{}}}
}

type stubObsHandler struct {
	action  string
	payload func() TaskContext
}

type stubObsJob struct{}

func (stubObsJob) Do(context.Context) error {
	return rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func NewCreateGrafanaInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  CreateGrafanaInstanceAction,
		payload: func() TaskContext { return &velez_api.CreateGrafanaInstanceTaskPayload{} },
	}
}
func NewDropGrafanaInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  DropGrafanaInstanceAction,
		payload: func() TaskContext { return &velez_api.DropGrafanaInstanceTaskPayload{} },
	}
}
func NewCreateLokiInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  CreateLokiInstanceAction,
		payload: func() TaskContext { return &velez_api.CreateLokiInstanceTaskPayload{} },
	}
}
func NewDropLokiInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  DropLokiInstanceAction,
		payload: func() TaskContext { return &velez_api.DropLokiInstanceTaskPayload{} },
	}
}
func NewCreateVictoriaMetricsInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  CreateVictoriaMetricsInstanceAction,
		payload: func() TaskContext { return &velez_api.CreateVictoriaMetricsInstanceTaskPayload{} },
	}
}
func NewDropVictoriaMetricsInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  DropVictoriaMetricsInstanceAction,
		payload: func() TaskContext { return &velez_api.DropVictoriaMetricsInstanceTaskPayload{} },
	}
}
func NewCreateTempoInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  CreateTempoInstanceAction,
		payload: func() TaskContext { return &velez_api.CreateTempoInstanceTaskPayload{} },
	}
}
func NewDropTempoInstanceHandler(deps ObservabilityAASJobsDeps) TaskHandler {
	return &stubObsHandler{
		action:  DropTempoInstanceAction,
		payload: func() TaskContext { return &velez_api.DropTempoInstanceTaskPayload{} },
	}
}

func NewApplyObservabilityConfigHandler(run func(ctx context.Context, force bool) error) TaskHandler {
	return &stubObsHandler{
		action:  ApplyObservabilityConfigAction,
		payload: func() TaskContext { return &velez_api.ApplyObservabilityConfigTaskPayload{} },
	}
}

func NewSetPgMetricsExporterHandler(run func(ctx context.Context, name string, enabled bool) error) TaskHandler {
	return &stubObsHandler{
		action:  SetPgMetricsExporterAction,
		payload: func() TaskContext { return &velez_api.SetPgMetricsExporterTaskPayload{} },
	}
}
