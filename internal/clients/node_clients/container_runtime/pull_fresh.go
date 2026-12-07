package container_runtime

import (
	"context"
	"io"

	"github.com/docker/docker/api/types/image"
	"go.redsock.ru/rerrors"
)

// PullImageFresh fetches the latest image even when it is already cached.
func (r *dockerRuntime) PullImageFresh(ctx context.Context, imageName string) error {
	reader, err := r.cli.ImagePull(ctx, imageName, image.PullOptions{})
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = io.Copy(io.Discard, reader)

	closeErr := reader.Close()

	if err != nil {
		return rerrors.Wrap(err)
	}

	if closeErr != nil {
		return rerrors.Wrap(closeErr)
	}

	return nil
}
