package container_runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
)

var (
	errWaitContainerMissing = errors.New("container not found in environment")
	errWaitContainerFailed  = errors.New("container wait failed")
)

// Wait waits for an owned container to stop and returns its exit code.
func (r *dockerRuntime) Wait(ctx context.Context, identifier string) (int32, error) {
	id, found, err := r.resolveOwnedContainer(ctx, identifier)
	if err != nil {
		return 0, rerrors.Wrap(err)
	}

	if !found {
		return 0, rerrors.Wrap(errWaitContainerMissing)
	}

	status, failures := r.cli.ContainerWait(ctx, id, container.WaitConditionNotRunning)
	select {
	case err = <-failures:
		if err != nil {
			return 0, rerrors.Wrap(err)
		}

		return 0, rerrors.Wrap(errWaitContainerMissing)
	case result := <-status:
		if result.Error != nil {
			return 0, fmt.Errorf("%w: %s", errWaitContainerFailed, result.Error.Message)
		}

		return int32(result.StatusCode), nil
	case <-ctx.Done():
		return 0, rerrors.Wrap(ctx.Err())
	}
}
