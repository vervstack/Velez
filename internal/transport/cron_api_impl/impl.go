package cron_api_impl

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
	velez_api.UnimplementedCronAPIServer

	cronJobs service.CronJobsService
}

func New(srv service.Services) *Impl {
	return &Impl{cronJobs: srv.CronJobs()}
}

func (impl *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterCronAPIServer(server, impl)
}

func (impl *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterCronAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering cron grpc2http handler")
	}

	return "/api/crons/", mux
}

func (impl *Impl) CreateCronJob(
	ctx context.Context, req *velez_api.CreateCronJob_Request,
) (*velez_api.CreateCronJob_Response, error) {
	resp, err := impl.cronJobs.CreateCronJob(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error calling create cron job")
	}

	return resp, nil
}

func (impl *Impl) ListCronJobs(
	ctx context.Context, req *velez_api.ListCronJobs_Request,
) (*velez_api.ListCronJobs_Response, error) {
	resp, err := impl.cronJobs.ListCronJobs(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing cron jobs")
	}

	return resp, nil
}

func (impl *Impl) GetCronJob(
	ctx context.Context, req *velez_api.GetCronJob_Request,
) (*velez_api.GetCronJob_Response, error) {
	resp, err := impl.cronJobs.GetCronJob(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error calling get cron job")
	}

	return resp, nil
}

func (impl *Impl) DeleteCronJob(
	ctx context.Context, req *velez_api.DeleteCronJob_Request,
) (*velez_api.DeleteCronJob_Response, error) {
	resp, err := impl.cronJobs.DeleteCronJob(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error calling delete cron job")
	}

	return resp, nil
}

func (impl *Impl) RunCronJob(
	ctx context.Context, req *velez_api.RunCronJob_Request,
) (*velez_api.RunCronJob_Response, error) {
	resp, err := impl.cronJobs.RunCronJob(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error calling run cron job")
	}

	return resp, nil
}
