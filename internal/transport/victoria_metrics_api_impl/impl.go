// Package victoria_metrics_api_impl implements VictoriaMetricsAPI transport.
package victoria_metrics_api_impl

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service"
)

type Impl struct {
	velez_api.UnimplementedVictoriaMetricsAPIServer

	svc service.VictoriaMetricsService
}

func New(svc service.VictoriaMetricsService) *Impl {
	return &Impl{svc: svc}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterVictoriaMetricsAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterVictoriaMetricsAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering victoriaMetrics grpc2http handler")
	}

	return "/api/victoria_metrics/", mux
}

func (i *Impl) CreateVictoriaMetricsInstance(
	ctx context.Context, req *velez_api.CreateVictoriaMetricsInstance_Request,
) (*velez_api.CreateVictoriaMetricsInstance_Response, error) {
	resp, err := i.svc.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListVictoriaMetricsInstances(
	ctx context.Context, _ *velez_api.ListVictoriaMetricsInstances_Request,
) (*velez_api.ListVictoriaMetricsInstances_Response, error) {
	resp, err := i.svc.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DropVictoriaMetricsInstance(
	ctx context.Context, req *velez_api.DropVictoriaMetricsInstance_Request,
) (*velez_api.DropVictoriaMetricsInstance_Response, error) {
	resp, err := i.svc.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetVictoriaMetricsInstanceCredentials(
	ctx context.Context, req *velez_api.GetVictoriaMetricsInstanceCredentials_Request,
) (*velez_api.GetVictoriaMetricsInstanceCredentials_Response, error) {
	resp, err := i.svc.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
