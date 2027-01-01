// Package redisaas implements Redis-as-a-Service from container labels and secrets.Store.
package redisaas

import (
	"context"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	maxServices = 1_000_000
	labelTrue   = "true"
)

type VcnNodes interface {
	ListNodes(ctx context.Context) ([]domain.VcnNode, error)
}

type Service struct {
	storage      storage.Storage
	vervServices service.VervServicesService
	secrets      secrets.Store
	jobsEngine   jobs.Engine
	runtimes     container_runtime.RuntimeResolver
	docker       node_clients.Docker
	provisioning service.ProvisioningService
	vcnNodes     VcnNodes
}

func New(
	store storage.Storage,
	vervServices service.VervServicesService,
	secretsStore secrets.Store,
	jobsEngine jobs.Engine,
	runtimeResolver container_runtime.RuntimeResolver,
	docker node_clients.Docker,
	provisioning service.ProvisioningService,
	vcnNodes VcnNodes,
) *Service {
	return &Service{
		storage:      store,
		vervServices: vervServices,
		secrets:      secretsStore,
		jobsEngine:   jobsEngine,
		runtimes:     runtimeResolver,
		docker:       docker,
		provisioning: provisioning,
		vcnNodes:     vcnNodes,
	}
}
