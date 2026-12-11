package velez_api_impl

import (
	"context"
	"slices"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func (impl *Impl) CheckPortAvailability(
	ctx context.Context, req *velez_api.CheckPortAvailability_Request,
) (*velez_api.CheckPortAvailability_Response, error) {
	port := req.GetPort()
	isInPool := false

	for _, available := range impl.portManager.AvailablePorts() {
		if uint32(available) == port {
			isInPool = true

			break
		}
	}

	if !isInPool {
		return &velez_api.CheckPortAvailability_Response{Reason: "outside this node's allowed pool"}, nil
	}

	_, isOwned := impl.portManager.PortOwner(port)
	if isOwned {
		return &velez_api.CheckPortAvailability_Response{Reason: "already occupied"}, nil
	}

	runtime, err := impl.runtimes.Runtime(ctx, "")
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	occupied, err := runtime.ListOccupiedPorts(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if slices.Contains(occupied, port) {
		return &velez_api.CheckPortAvailability_Response{Reason: "already occupied"}, nil
	}

	return &velez_api.CheckPortAvailability_Response{Available: true}, nil
}
