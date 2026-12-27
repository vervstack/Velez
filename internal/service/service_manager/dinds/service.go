// Package dinds implements service.DindService - Docker-in-Docker daemons. A
// DinD is a normal Velez service; only the dind-specific facts get their own
// linked row, velez.dind_instances.
package dinds

import (
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/storage"
)

type DindServiceImpl struct {
	dataStorage  storage.Storage
	vervServices service.VervServicesService
	jobsEngine   jobs.Engine
	docker       node_clients.Docker
	secretsStore secrets.Store
	runtimes     container_runtime.RuntimeResolver
}

func New(
	dataStorage storage.Storage, vervServices service.VervServicesService,
	jobsEngine jobs.Engine, docker node_clients.Docker,
	secretsStore secrets.Store, runtimes container_runtime.RuntimeResolver,
) *DindServiceImpl {
	return &DindServiceImpl{
		dataStorage:  dataStorage,
		vervServices: vervServices,
		jobsEngine:   jobsEngine,
		docker:       docker,
		secretsStore: secretsStore,
		runtimes:     runtimes,
	}
}
