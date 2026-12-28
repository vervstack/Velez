package control_plane_api_impl

import (
	"context"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (impl *Impl) ListEnvironments(
	_ context.Context,
	_ *pb.ListEnvironments_Request,
) (*pb.ListEnvironments_Response, error) {
	env := &pb.Environment{Id: 1, Name: environments.DefaultEnvironmentName, Suffix: impl.defaultSuffix}
	resp := &pb.ListEnvironments_Response{Environments: []*pb.Environment{env}}

	return resp, nil
}
