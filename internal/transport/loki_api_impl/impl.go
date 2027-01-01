// Package loki_api_impl implements LokiAPI transport.
package loki_api_impl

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
	velez_api.UnimplementedLokiAPIServer

	svc service.LokiService
}

func New(svc service.LokiService) *Impl {
	return &Impl{svc: svc}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterLokiAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterLokiAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering loki grpc2http handler")
	}

	return "/api/loki/", mux
}

func (i *Impl) CreateLokiInstance(
	ctx context.Context, req *velez_api.CreateLokiInstance_Request,
) (*velez_api.CreateLokiInstance_Response, error) {
	resp, err := i.svc.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListLokiInstances(
	ctx context.Context, _ *velez_api.ListLokiInstances_Request,
) (*velez_api.ListLokiInstances_Response, error) {
	resp, err := i.svc.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DropLokiInstance(
	ctx context.Context, req *velez_api.DropLokiInstance_Request,
) (*velez_api.DropLokiInstance_Response, error) {
	resp, err := i.svc.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetLokiInstanceCredentials(
	ctx context.Context, req *velez_api.GetLokiInstanceCredentials_Request,
) (*velez_api.GetLokiInstanceCredentials_Response, error) {
	resp, err := i.svc.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
