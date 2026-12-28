package control_plane_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (impl *Impl) CreateEnvironment(
	_ context.Context,
	_ *pb.CreateEnvironment_Request,
) (*pb.CreateEnvironment_Response, error) {
	return nil, rerrors.Wrap(user_errors.ErrSingleEnvironmentMode)
}
