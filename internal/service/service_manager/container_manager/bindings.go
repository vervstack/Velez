package container_manager

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	observed "go.vervstack.ru/Velez/internal/storage/containers"
)

// boundServiceNames maps container name to the service it is bound to on this
// node. Empty when no bindings backend is live (single mode).
func (c *ContainerServiceImpl) boundServiceNames(ctx context.Context, environment string) (map[string]string, error) {
	names := make(map[string]string)

	if c.containers == nil {
		return names, nil
	}

	containersStorage := c.containers.Containers()
	if containersStorage == nil {
		return names, nil
	}

	list, err := observed.ListByNode(ctx, containersStorage, domain.SelfNodeId, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing observed containers")
	}

	for _, row := range list {
		if row.ServiceName.Valid {
			names[row.Name] = row.ServiceName.String
		}
	}

	return names, nil
}
