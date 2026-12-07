package runners_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (impl *Impl) ValidateRunnerCredentials(
	ctx context.Context,
	req *pb.ValidateRunnerCredentials_Request,
) (*pb.ValidateRunnerCredentials_Response, error) {
	github := req.GetGithub()
	if github == nil {
		return nil, rerrors.Wrap(user_errors.ErrRunnerProviderUnsupported)
	}

	serviceReq := domain.ValidateRunnerCredentialsReq{
		Scope:       req.GetScope(),
		Target:      req.GetTarget(),
		AccessToken: github.GetAccessToken(),
	}

	err := impl.runnersService.ValidateRunnerCredentials(ctx, serviceReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error validating runner credentials")
	}

	resp := &pb.ValidateRunnerCredentials_Response{}

	return resp, nil
}
