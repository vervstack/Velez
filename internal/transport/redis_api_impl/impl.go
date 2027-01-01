// Package redis_api_impl implements the RedisAPI gRPC/HTTP transport.
package redis_api_impl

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
	velez_api.UnimplementedRedisAPIServer

	redis service.RedisService
}

func New(services service.Services) *Impl {
	return &Impl{redis: services.Redis()}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterRedisAPIServer(server, i)
}

func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterRedisAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering redis grpc2http handler")
	}

	return "/api/redis/", mux
}

func (i *Impl) CreateRedisInstance(
	ctx context.Context, req *velez_api.CreateRedisInstance_Request,
) (*velez_api.CreateRedisInstance_Response, error) {
	resp, err := i.redis.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListRedisInstances(
	ctx context.Context, _ *velez_api.ListRedisInstances_Request,
) (*velez_api.ListRedisInstances_Response, error) {
	resp, err := i.redis.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing redis instances")
	}

	return resp, nil
}

func (i *Impl) DropRedisInstance(
	ctx context.Context, req *velez_api.DropRedisInstance_Request,
) (*velez_api.DropRedisInstance_Response, error) {
	resp, err := i.redis.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetRedisInstanceCredentials(
	ctx context.Context, req *velez_api.GetRedisInstanceCredentials_Request,
) (*velez_api.GetRedisInstanceCredentials_Response, error) {
	resp, err := i.redis.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) AddRedisNode(
	ctx context.Context, req *velez_api.AddRedisNode_Request,
) (*velez_api.AddRedisNode_Response, error) {
	resp, err := i.redis.AddNode(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetRedisTopology(
	ctx context.Context, req *velez_api.GetRedisTopology_Request,
) (*velez_api.GetRedisTopology_Response, error) {
	resp, err := i.redis.GetTopology(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
