package pgaas_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (impl *Impl) CreatePgInstance(
	ctx context.Context,
	req *pb.CreatePgInstance_Request,
) (*pb.CreatePgInstance_Response, error) {
	err := user_errors.ValidatePublishedPort(req.IsPortPublished, req.ExposeToPort)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	serviceReq := domain.CreatePgInstanceReq{
		Name:            req.GetName(),
		Environment:     req.GetEnvironment(),
		Box:             req.GetBox(),
		ExposeToPort:    req.GetExposeToPort(),
		IsPortPublished: req.IsPortPublished,
		OwnerService:    req.GetOwnerService(),
		// The wire request carries no isolation field yet - see
		// domain.CreatePgInstanceReq.Isolation's doc comment. Every request
		// through this transport asks for separate_instance, the only
		// provisionable isolation mode today.
		Isolation: pb.PgInstanceIsolation_PG_INSTANCE_ISOLATION_SEPARATE_INSTANCE,
	}

	err = impl.postgresService.CreatePgInstance(ctx, serviceReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating pg instance")
	}

	resp := &pb.CreatePgInstance_Response{
		EntityId: req.GetName(),
		Action:   jobs.CreatePgInstanceAction,
	}

	return resp, nil
}
