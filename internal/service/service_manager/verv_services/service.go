package verv_services

import (
	"context"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/storage"
)

type CronJobWriter interface {
	Upsert(ctx context.Context, job *velez_api.CronJob) error
}

type VervServicesServiceImpl struct {
	cronJobs    CronJobWriter
	dataStorage storage.Storage

	containerService service.ContainerService
	docker           node_clients.Docker

	// runtimes resolves the ContainerRuntime serving a given environment -
	// see docs/container_runtimes. Stop/Restart/Remove/GetServiceMetrics
	// route through it (instead of calling docker directly) so they resolve
	// against the smerd's actual environment rather than always PROD - see
	// docs/container_runtimes/roadmap.md's Stage 2.
	runtimes container_runtime.RuntimeResolver

	// vervSource reads .verv/ descriptor files out of a service's image, for
	// GetVervonomicon and CreateDeployFromVervonomicon.
	vervSource service.VervonomiconSource

	// configService reads a service's live matreshka config, for resource
	// reconciliation (GetVervonomicon and CreateDeployFromVervonomicon) - see
	// docs/features/vervonomicon.md's "Resource reconciliation".
	configService service.ConfigurationService

	addressBook service.AddressBook
}

func New(
	dataStorage storage.Storage,
	containerService service.ContainerService,
	docker node_clients.Docker,
	runtimes container_runtime.RuntimeResolver,
	vervSource service.VervonomiconSource,
	configService service.ConfigurationService,
	addressBook service.AddressBook,
) *VervServicesServiceImpl {
	return &VervServicesServiceImpl{
		dataStorage: dataStorage,

		containerService: containerService,
		docker:           docker,
		runtimes:         runtimes,
		vervSource:       vervSource,
		configService:    configService,
		addressBook:      addressBook,
	}
}

// IsStatefull reports whether the live storage backend is Postgres. Resolved
// per call so a runtime swap from local_storage is picked up immediately.
func (v *VervServicesServiceImpl) IsStatefull() bool {
	return v.dataStorage.IsStatefull()
}

func (v *VervServicesServiceImpl) SetCronJobs(cronJobs CronJobWriter) {
	v.cronJobs = cronJobs
}

// environments returns the environments storage of whatever storage backend is
// currently live. It's resolved per call (rather than cached in a field) so a
// runtime swap from local_storage to postgres - see
// cluster_clients.ClusterStateManagerContainer.Set - is picked up immediately.
// This replaces the old, separate storage.EnvironmentsStorageContainer, which
// duplicated the swap mechanism the state manager container already provides.
func (v *VervServicesServiceImpl) environments() storage.EnvironmentsStorage {
	return v.dataStorage.Environments()
}

// registries mirrors environments() - resolved per call so a runtime storage
// swap is picked up immediately.
func (v *VervServicesServiceImpl) registries() storage.RegistriesStorage {
	return v.dataStorage.Registries()
}

// boxes mirrors environments() - resolved per call so a runtime storage swap
// is picked up immediately.
func (v *VervServicesServiceImpl) boxes() storage.ResourceBoxesStorage {
	return v.dataStorage.ResourceBoxes()
}
