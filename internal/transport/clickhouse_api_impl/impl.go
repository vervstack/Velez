// Package clickhouse_api_impl implements the ClickhouseAPI gRPC and HTTP gateway transport.
package clickhouse_api_impl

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
	velez_api.UnimplementedClickhouseAPIServer

	clickhouse service.ClickhouseService
}

func New(services service.Services) *Impl {
	return &Impl{clickhouse: services.Clickhouse()}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterClickhouseAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterClickhouseAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Ctx(ctx).Error().Err(err).Msg("error registering clickhouse grpc-gateway handler")
	}

	return "/api/clickhouse/", mux
}

func (i *Impl) CreateClickhouseInstance(
	ctx context.Context, req *velez_api.CreateClickhouseInstance_Request,
) (*velez_api.CreateClickhouseInstance_Response, error) {
	resp, err := i.clickhouse.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListClickhouseInstances(
	ctx context.Context, _ *velez_api.ListClickhouseInstances_Request,
) (*velez_api.ListClickhouseInstances_Response, error) {
	resp, err := i.clickhouse.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing clickhouse instances")
	}

	return resp, nil
}

func (i *Impl) DropClickhouseInstance(
	ctx context.Context, req *velez_api.DropClickhouseInstance_Request,
) (*velez_api.DropClickhouseInstance_Response, error) {
	resp, err := i.clickhouse.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetClickhouseInstanceCredentials(
	ctx context.Context, req *velez_api.GetClickhouseInstanceCredentials_Request,
) (*velez_api.GetClickhouseInstanceCredentials_Response, error) {
	resp, err := i.clickhouse.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) AddClickhouseNode(
	ctx context.Context, req *velez_api.AddClickhouseNode_Request,
) (*velez_api.AddClickhouseNode_Response, error) {
	resp, err := i.clickhouse.AddNode(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetClickhouseTopology(
	ctx context.Context, req *velez_api.GetClickhouseTopology_Request,
) (*velez_api.GetClickhouseTopology_Response, error) {
	resp, err := i.clickhouse.GetTopology(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListClickhouseDatabases(
	ctx context.Context, req *velez_api.ListClickhouseDatabases_Request,
) (*velez_api.ListClickhouseDatabases_Response, error) {
	resp, err := i.clickhouse.ListDatabases(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing clickhouse databases")
	}

	return resp, nil
}

func (i *Impl) CreateClickhouseDatabase(
	ctx context.Context, req *velez_api.CreateClickhouseDatabase_Request,
) (*velez_api.CreateClickhouseDatabase_Response, error) {
	resp, err := i.clickhouse.CreateDatabase(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DeleteClickhouseDatabase(
	ctx context.Context, req *velez_api.DeleteClickhouseDatabase_Request,
) (*velez_api.DeleteClickhouseDatabase_Response, error) {
	resp, err := i.clickhouse.DeleteDatabase(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
