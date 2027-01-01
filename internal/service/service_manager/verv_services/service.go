package verv_services

import (
	"context"
	"time"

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

	resourceTasks            DeclarativeTaskEngine
	redisResources           DeclarativeRedisCredentials
	clickhouseResources      DeclarativeClickhouseCredentials
	instanceLookup           declarativeInstanceLookup
	resourceProvisionTimeout time.Duration
}

func New(
	dataStorage storage.Storage,
	containerService service.ContainerService,
	_ node_clients.Docker,
	runtimes container_runtime.RuntimeResolver,
	vervSource service.VervonomiconSource,
	configService service.ConfigurationService,
	addressBook service.AddressBook,
) *VervServicesServiceImpl {
	instanceLookup := &runtimeInstanceLookup{runtimes: runtimes}

	return &VervServicesServiceImpl{
		dataStorage: dataStorage,

		containerService: containerService,
		runtimes:         runtimes,
		vervSource:       vervSource,
		configService:    configService,
		addressBook:      addressBook,
		instanceLookup:   instanceLookup,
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

// registries is resolved per call so runtime storage swaps are picked up.
func (v *VervServicesServiceImpl) registries() storage.RegistriesStorage {
	return v.dataStorage.Registries()
}

// boxes is resolved per call so a runtime storage swap
// is picked up immediately.
func (v *VervServicesServiceImpl) boxes() storage.ResourceBoxesStorage {
	return v.dataStorage.ResourceBoxes()
}
