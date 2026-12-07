package velez_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func (impl *Impl) StartContainer(
	ctx context.Context, req *velez_api.StartContainer_Request,
) (*velez_api.StartContainer_Response, error) {
	_, err := impl.resolveEnvironment(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = impl.smerdService.StartContainer(ctx, req.GetId(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error starting container")
	}

	return &velez_api.StartContainer_Response{}, nil
}

func (impl *Impl) StopContainer(
	ctx context.Context, req *velez_api.StopContainer_Request,
) (*velez_api.StopContainer_Response, error) {
	_, err := impl.resolveEnvironment(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = impl.smerdService.StopContainer(ctx, req.GetId(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error stopping container")
	}

	return &velez_api.StopContainer_Response{}, nil
}

func (impl *Impl) RestartContainer(
	ctx context.Context, req *velez_api.RestartContainer_Request,
) (*velez_api.RestartContainer_Response, error) {
	_, err := impl.resolveEnvironment(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = impl.smerdService.RestartContainer(ctx, req.GetId(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error restarting container")
	}

	return &velez_api.RestartContainer_Response{}, nil
}
