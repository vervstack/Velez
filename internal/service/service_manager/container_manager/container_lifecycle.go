package container_manager

import (
	"context"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (c *ContainerServiceImpl) lifecycleRuntime(
	ctx context.Context, id, environment string,
) (container_runtime.ContainerRuntime, error) {
	runtime, err := c.runtimes.Runtime(ctx, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	_, found, err := runtime.Inspect(ctx, id)
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting container")
	}

	if !found {
		return nil, rerrors.Wrap(user_errors.ErrNoSuchContainer)
	}

	return runtime, nil
}

func (c *ContainerServiceImpl) StartContainer(ctx context.Context, id, environment string) error {
	runtime, err := c.lifecycleRuntime(ctx, id, environment)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = runtime.Start(ctx, id)
	if err != nil {
		return rerrors.Wrap(err, "error starting container")
	}

	return nil
}

func (c *ContainerServiceImpl) StopContainer(ctx context.Context, id, environment string) error {
	runtime, err := c.lifecycleRuntime(ctx, id, environment)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = runtime.Stop(ctx, id)
	if err != nil {
		return rerrors.Wrap(err, "error stopping container")
	}

	return nil
}

func (c *ContainerServiceImpl) RestartContainer(ctx context.Context, id, environment string) error {
	runtime, err := c.lifecycleRuntime(ctx, id, environment)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = runtime.Restart(ctx, id)
	if err != nil {
		return rerrors.Wrap(err, "error restarting container")
	}

	return nil
}
