// Package observability_api_impl implements ObservabilityAPI transport.
package observability_api_impl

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
	velez_api.UnimplementedObservabilityAPIServer

	svc service.ObservabilityPluginService
}

func New(svc service.ObservabilityPluginService) *Impl {
	return &Impl{svc: svc}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterObservabilityAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterObservabilityAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering observability grpc2http handler")
	}

	return "/api/observability/", mux
}

func (i *Impl) GetObservabilityConfig(
	ctx context.Context, _ *velez_api.GetObservabilityConfig_Request,
) (*velez_api.GetObservabilityConfig_Response, error) {
	resp, err := i.svc.GetConfig(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &velez_api.GetObservabilityConfig_Response{Config: resp}, nil
}

func (i *Impl) UpdateObservabilityConfig(
	ctx context.Context, req *velez_api.UpdateObservabilityConfig_Request,
) (*velez_api.UpdateObservabilityConfig_Response, error) {
	resp, err := i.svc.UpdateConfig(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) PingObservabilityTarget(
	ctx context.Context, req *velez_api.PingObservabilityTarget_Request,
) (*velez_api.PingObservabilityTarget_Response, error) {
	resp, err := i.svc.PingTarget(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetServiceObservability(
	ctx context.Context, req *velez_api.GetServiceObservability_Request,
) (*velez_api.GetServiceObservability_Response, error) {
	resp, err := i.svc.GetServiceObservability(ctx, req.GetServiceKey())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &velez_api.GetServiceObservability_Response{Observability: resp}, nil
}

func (i *Impl) UpdateServiceObservability(
	ctx context.Context, req *velez_api.UpdateServiceObservability_Request,
) (*velez_api.UpdateServiceObservability_Response, error) {
	resp, err := i.svc.UpdateServiceObservability(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) SetPostgresMetricsExporter(
	ctx context.Context, req *velez_api.SetPostgresMetricsExporter_Request,
) (*velez_api.SetPostgresMetricsExporter_Response, error) {
	resp, err := i.svc.SetPostgresMetricsExporter(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
