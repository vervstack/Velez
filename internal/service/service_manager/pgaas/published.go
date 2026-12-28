package pgaas

import (
	"context"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	tcpProtocol = "tcp"
)

type publishedContainer struct {
	environment domain.Environment
	ports       []container.Port
}

func (p publishedContainer) exposedPort(containerPort int32) *uint32 {
	for _, port := range p.ports {
		if int32(port.PrivatePort) == containerPort && port.Type == tcpProtocol && port.PublicPort != 0 {
			exposed := uint32(port.PublicPort)

			return &exposed
		}
	}

	return nil
}

// publishedContainers maps the VervServiceLabel value to the container's port
// bindings from the default environment.
func (s *PostgresServiceImpl) publishedContainers(
	ctx context.Context, labelFilter map[string]string,
) (map[string]publishedContainer, error) {
	environment, err := environments.Resolve(ctx, s.dataStorage.Environments(), environments.DefaultEnvironmentName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving environment")
	}

	runtime, err := s.runtimes.Runtime(ctx, environment.Name)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{Environment: environment.Name, Label: labelFilter}

	list, err := runtime.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	out := make(map[string]publishedContainer)

	for _, summary := range list {
		name, ok := summary.Labels[labels.VervServiceLabel]
		if ok {
			out[name] = publishedContainer{environment: environment, ports: summary.Ports}
		}
	}

	return out, nil
}
