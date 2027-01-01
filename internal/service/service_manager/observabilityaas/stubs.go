package observabilityaas

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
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
	Provisioning    service.ProvisioningService
	AddressBook     service.AddressBook
	ConfigResolver  service.ServiceConfigResolver
}

type GrafanaService struct{}

type LokiService struct{}

type VictoriaMetricsService struct{}

type TempoService struct{}

func NewGrafana(deps Deps) *GrafanaService                 { return &GrafanaService{} }
func NewLoki(deps Deps) *LokiService                       { return &LokiService{} }
func NewVictoriaMetrics(deps Deps) *VictoriaMetricsService { return &VictoriaMetricsService{} }
func NewTempo(deps Deps) *TempoService                     { return &TempoService{} }

func (s *GrafanaService) CreateInstance(
	context.Context, *velez_api.CreateGrafanaInstance_Request,
) (*velez_api.CreateGrafanaInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *GrafanaService) ListInstances(
	context.Context,
) (*velez_api.ListGrafanaInstances_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *GrafanaService) DropInstance(
	context.Context, string,
) (*velez_api.DropGrafanaInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *GrafanaService) GetInstanceCredentials(
	context.Context, string,
) (*velez_api.GetGrafanaInstanceCredentials_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *LokiService) CreateInstance(
	context.Context, *velez_api.CreateLokiInstance_Request,
) (*velez_api.CreateLokiInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *LokiService) ListInstances(
	context.Context,
) (*velez_api.ListLokiInstances_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *LokiService) DropInstance(
	context.Context, string,
) (*velez_api.DropLokiInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *LokiService) GetInstanceCredentials(
	context.Context, string,
) (*velez_api.GetLokiInstanceCredentials_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *VictoriaMetricsService) CreateInstance(
	context.Context, *velez_api.CreateVictoriaMetricsInstance_Request,
) (*velez_api.CreateVictoriaMetricsInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *VictoriaMetricsService) ListInstances(
	context.Context,
) (*velez_api.ListVictoriaMetricsInstances_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *VictoriaMetricsService) DropInstance(
	context.Context, string,
) (*velez_api.DropVictoriaMetricsInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *VictoriaMetricsService) GetInstanceCredentials(
	context.Context, string,
) (*velez_api.GetVictoriaMetricsInstanceCredentials_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *TempoService) CreateInstance(
	context.Context, *velez_api.CreateTempoInstance_Request,
) (*velez_api.CreateTempoInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *TempoService) ListInstances(
	context.Context,
) (*velez_api.ListTempoInstances_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *TempoService) DropInstance(
	context.Context, string,
) (*velez_api.DropTempoInstance_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}

func (s *TempoService) GetInstanceCredentials(
	context.Context, string,
) (*velez_api.GetTempoInstanceCredentials_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrObservabilityUnimplemented)
}
