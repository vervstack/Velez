package couchdb

import (
	"context"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	httpScheme           = "http://"
	DefaultContainerPort = 5984
)

// BaseUrl resolves the address Velez reaches the CouchDB HTTP API on.
func BaseUrl(
	ctx context.Context,
	runtime container_runtime.ContainerRuntime,
	containerName string,
) (string, error) {
	info, isFound, err := runtime.Inspect(ctx, containerName)
	if err != nil {
		return "", rerrors.Wrap(err, "error inspecting couchdb container")
	}

	if !isFound {
		return "", rerrors.Wrap(user_errors.ErrNotFound, "couchdb container not found")
	}

	return BaseUrlFromInspect(runtime, info)
}

// BaseUrlFromInspect resolves the CouchDB HTTP API URL from an already-inspected container.
func BaseUrlFromInspect(runtime container_runtime.ContainerRuntime, info container.InspectResponse) (string, error) {
	address, err := runtime.ContainerAddress(info, DefaultContainerPort)
	if err != nil {
		return "", rerrors.Wrap(err, "error resolving couchdb address")
	}

	return httpScheme + address, nil
}
