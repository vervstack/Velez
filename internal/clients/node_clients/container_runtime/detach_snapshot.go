package container_runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"

	"github.com/docker/docker/api/types/image"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	detachedGarageImagePrefix = "velez-onboarding/garage:"
)

type detachedImageConfig struct {
	reference string
	platform  string
	env       []string
}

func detachedImageReference(name string) string {
	digest := sha256.Sum256([]byte(name))

	return detachedGarageImagePrefix + hex.EncodeToString(digest[:])
}

func detachedImagePlatform(info image.InspectResponse) string {
	platform := info.Os + "/" + info.Architecture
	if info.Variant != "" {
		platform += "/" + info.Variant
	}

	return platform
}

func (r *dockerRuntime) importDetachedContainer(ctx context.Context, id string, detached detachedImageConfig) error {
	// Docker commit inherits labels from its source. Importing the exported
	// root filesystem makes a clean image while keeping live writable files.
	// Docker exports the filesystem under the mounts; the swap reattaches
	// the original volumes and bind mounts.
	archive, err := r.cli.ContainerExport(ctx, id)
	if err != nil {
		return rerrors.Wrap(err, "error exporting detached Garage filesystem")
	}

	defer func() { _ = archive.Close() }()

	source := image.ImportSource{SourceName: "-", Source: archive}
	opts := image.ImportOptions{Platform: detached.platform}

	response, err := r.cli.ImageImport(ctx, source, detached.reference, opts)
	if err != nil {
		return rerrors.Wrap(err, "error importing detached Garage filesystem")
	}

	defer func() { _ = response.Close() }()

	decoder := json.NewDecoder(response)

	for {
		var progress struct {
			Error string `json:"error"`
		}

		err = decoder.Decode(&progress)
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil || progress.Error != "" {
			return rerrors.Wrap(user_errors.ErrGaragePreservation)
		}
	}
}
