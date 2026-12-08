package local_storage

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func containerName(names []string) string {
	if len(names) == 0 {
		return ""
	}

	return strings.TrimPrefix(names[0], "/")
}

type dockerServiceDepsStorage struct {
	docker node_clients.Docker
}

func newServiceDepsStorage(docker node_clients.Docker) *dockerServiceDepsStorage {
	return &dockerServiceDepsStorage{docker: docker}
}

func (d *dockerServiceDepsStorage) UpsertDependency(_ context.Context, _, _, _ string) error {
	return nil
}

func (d *dockerServiceDepsStorage) GetDependencies(ctx context.Context,
	serviceName string,
) ([]domain.ServiceDependency, error) {
	labelFilter := map[string]string{
		labels.VervServiceLabel: serviceName,
	}
	listReq := &pb.ListSmerds_Request{
		Label: labelFilter,
	}

	containers, err := d.docker.ListContainers(ctx, listReq, allEnvironments)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	seen := make(map[string]bool)

	var result []domain.ServiceDependency

	for _, c := range containers {
		_, isSidecar := c.Labels[labels.Sidecar]
		if isSidecar {
			continue
		}

		dependsOn := c.Labels[labels.DependsOnLabel]
		if dependsOn != "" {
			targets := strings.SplitSeq(dependsOn, ",")
			for target := range targets {
				target = strings.TrimSpace(target)
				if target == "" {
					continue
				}

				if seen[target] {
					continue
				}

				seen[target] = true

				dep := domain.ServiceDependency{
					SourceService: serviceName,
					TargetService: target,
					NodeType:      domain.NodeTypeService,
				}

				result = append(result, dep)
			}
		} else {
			name := containerName(c.Names)
			if name != "" && name != serviceName {
				dep := domain.ServiceDependency{
					SourceService: serviceName,
					TargetService: name,
					NodeType:      domain.NodeTypeResource,
				}

				result = append(result, dep)
			}
		}
	}

	return result, nil
}

func (d *dockerServiceDepsStorage) GetCallers(ctx context.Context,
	serviceName string,
) ([]domain.ServiceDependency, error) {
	listReq := &pb.ListSmerds_Request{}

	containers, err := d.docker.ListContainers(ctx, listReq, allEnvironments)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	var result []domain.ServiceDependency

	for _, c := range containers {
		dependsOn := c.Labels[labels.DependsOnLabel]
		if dependsOn == "" {
			continue
		}

		targets := strings.Split(dependsOn, ",")
		found := false

		for _, target := range targets {
			target = strings.TrimSpace(target)
			if target == serviceName {
				found = true

				break
			}
		}

		if !found {
			continue
		}

		sourceService := c.Labels[labels.VervServiceLabel]
		if sourceService == "" {
			continue
		}

		dep := domain.ServiceDependency{
			SourceService: sourceService,
			TargetService: serviceName,
		}

		result = append(result, dep)
	}

	return result, nil
}

func (d *dockerServiceDepsStorage) DeleteDependenciesOf(_ context.Context, _ string) error {
	return nil
}

func (d *dockerServiceDepsStorage) DeleteDependency(_ context.Context, _, _ string) error {
	return nil
}
