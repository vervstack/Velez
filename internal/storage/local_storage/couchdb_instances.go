package local_storage

import (
	"context"
	"sort"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/container_derived"
)

const (
	defaultCouchdbAdminUser = "admin"
	defaultCouchdbPort      = int32(5984)
)

// dockerCouchdbInstances is the single-node/dev storage.CouchdbInstancesStorage:
// there is no velez.couchdb_instances table, so a running container labelled
// labels.CouchdbInstanceLabel is the system of record.
type dockerCouchdbInstances struct {
	docker node_clients.Docker
}

func newCouchdbInstancesStorage(docker node_clients.Docker) *dockerCouchdbInstances {
	return &dockerCouchdbInstances{
		docker: docker,
	}
}

func (d *dockerCouchdbInstances) UpsertCouchdbInstance(
	_ context.Context, req domain.UpsertCouchdbInstanceReq,
) (domain.CouchdbInstance, error) {
	instance := domain.CouchdbInstance{
		ServiceId: req.ServiceId, AdminUsername: req.AdminUsername, SecretRef: req.SecretRef, Port: req.Port,
	}

	return instance, nil
}

func (d *dockerCouchdbInstances) GetCouchdbInstanceByServiceID(
	ctx context.Context, serviceID int64,
) (domain.CouchdbInstance, error) {
	instances, err := d.listFromContainers(ctx)
	if err != nil {
		return domain.CouchdbInstance{}, rerrors.Wrap(err)
	}

	for _, instance := range instances {
		if instance.ServiceId == serviceID {
			return instance, nil
		}
	}

	return domain.CouchdbInstance{}, rerrors.Wrap(user_errors.ErrNotFound, "couchdb instance not found")
}

func (d *dockerCouchdbInstances) ListCouchdbInstances(ctx context.Context) ([]domain.CouchdbInstance, error) {
	fromContainers, err := d.listFromContainers(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	sort.Slice(fromContainers, func(i, j int) bool {
		return fromContainers[i].ServiceId < fromContainers[j].ServiceId
	})

	return fromContainers, nil
}

func (d *dockerCouchdbInstances) DeleteCouchdbInstance(_ context.Context, _ int64) error {
	return nil
}

func (d *dockerCouchdbInstances) listFromContainers(ctx context.Context) ([]domain.CouchdbInstance, error) {
	req := &pb.ListSmerds_Request{}

	containers, err := d.docker.ListContainers(ctx, req, allEnvironments)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb containers")
	}

	out := make([]domain.CouchdbInstance, 0, len(containers))
	for _, c := range containers {
		if c.Labels[labels.CouchdbInstanceLabel] == "" {
			continue
		}

		serviceName := container_derived.ServiceName(c.Labels, c.Names)
		if serviceName == "" {
			continue
		}

		bareName := strings.TrimPrefix(serviceName, labels.CouchdbNamePrefix)
		createdAt := time.Unix(c.Created, 0)

		info, inspectErr := d.docker.Client().ContainerInspect(ctx, c.ID)
		if inspectErr != nil {
			return nil, rerrors.Wrap(inspectErr, "error inspecting couchdb container")
		}

		adminUser := container_derived.EnvValue(info.Config.Env, "COUCHDB_USER")
		if adminUser == "" {
			adminUser = defaultCouchdbAdminUser
		}

		out = append(out, domain.CouchdbInstance{
			ServiceId:     serviceIDFromName(serviceName),
			AdminUsername: adminUser,
			SecretRef:     domain.CouchdbAdminPasswordSecretRef(bareName).String(),
			Port:          defaultCouchdbPort,
			CreatedAt:     createdAt,
			UpdatedAt:     createdAt,
		})
	}

	return out, nil
}
