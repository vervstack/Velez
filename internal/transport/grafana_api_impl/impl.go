// Package grafana_api_impl implements GrafanaAPI transport.
package grafana_api_impl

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
	velez_api.UnimplementedGrafanaAPIServer

	svc service.GrafanaService
}

func New(svc service.GrafanaService) *Impl {
	return &Impl{svc: svc}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterGrafanaAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterGrafanaAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering grafana grpc2http handler")
	}

	return "/api/grafana/", mux
}

func (i *Impl) CreateGrafanaInstance(
	ctx context.Context, req *velez_api.CreateGrafanaInstance_Request,
) (*velez_api.CreateGrafanaInstance_Response, error) {
	resp, err := i.svc.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListGrafanaInstances(
	ctx context.Context, _ *velez_api.ListGrafanaInstances_Request,
) (*velez_api.ListGrafanaInstances_Response, error) {
	resp, err := i.svc.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DropGrafanaInstance(
	ctx context.Context, req *velez_api.DropGrafanaInstance_Request,
) (*velez_api.DropGrafanaInstance_Response, error) {
	resp, err := i.svc.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetGrafanaInstanceCredentials(
	ctx context.Context, req *velez_api.GetGrafanaInstanceCredentials_Request,
) (*velez_api.GetGrafanaInstanceCredentials_Response, error) {
	resp, err := i.svc.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
