// Package tempo_api_impl implements TempoAPI transport.
package tempo_api_impl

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
	velez_api.UnimplementedTempoAPIServer

	svc service.TempoService
}

func New(svc service.TempoService) *Impl {
	return &Impl{svc: svc}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterTempoAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterTempoAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering tempo grpc2http handler")
	}

	return "/api/tempo/", mux
}

func (i *Impl) CreateTempoInstance(
	ctx context.Context, req *velez_api.CreateTempoInstance_Request,
) (*velez_api.CreateTempoInstance_Response, error) {
	resp, err := i.svc.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListTempoInstances(
	ctx context.Context, _ *velez_api.ListTempoInstances_Request,
) (*velez_api.ListTempoInstances_Response, error) {
	resp, err := i.svc.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DropTempoInstance(
	ctx context.Context, req *velez_api.DropTempoInstance_Request,
) (*velez_api.DropTempoInstance_Response, error) {
	resp, err := i.svc.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetTempoInstanceCredentials(
	ctx context.Context, req *velez_api.GetTempoInstanceCredentials_Request,
) (*velez_api.GetTempoInstanceCredentials_Response, error) {
	resp, err := i.svc.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
