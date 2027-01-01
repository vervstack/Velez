package service_manager

import (
	"context"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/address_book"
	"go.vervstack.ru/Velez/internal/service/service_manager/autoupdate"
	"go.vervstack.ru/Velez/internal/service/service_manager/clickhouseaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/configresolver"
	"go.vervstack.ru/Velez/internal/service/service_manager/configurator"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/service_manager/couchdbaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/cronjobs"
	"go.vervstack.ru/Velez/internal/service/service_manager/dinds"
	"go.vervstack.ru/Velez/internal/service/service_manager/haproxyaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/image_versions"
	"go.vervstack.ru/Velez/internal/service/service_manager/network_manager"
	"go.vervstack.ru/Velez/internal/service/service_manager/nodes_service"
	"go.vervstack.ru/Velez/internal/service/service_manager/pgaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/plugins"
	"go.vervstack.ru/Velez/internal/service/service_manager/provisioning"
	"go.vervstack.ru/Velez/internal/service/service_manager/redisaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/registryaas"
	"go.vervstack.ru/Velez/internal/service/service_manager/runneraas"
	"go.vervstack.ru/Velez/internal/service/service_manager/s3aas"
	"go.vervstack.ru/Velez/internal/service/service_manager/settings"
	"go.vervstack.ru/Velez/internal/service/service_manager/transfer_in"
	"go.vervstack.ru/Velez/internal/service/service_manager/transfer_out"
	"go.vervstack.ru/Velez/internal/service/service_manager/verv_services"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/webserveraas"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
)

var (
	errCronStorageUnavailable = rerrors.New("cron storage unavailable")
)

type ServiceManager struct {
	containerManager *container_manager.ContainerServiceImpl
	configurator     *configurator.ConfigurationServiceImpl
	vervServices     *verv_services.VervServicesServiceImpl

	docker      node_clients.Docker
	nodeService *nodes_service.NodeServiceImpl

	pluginService            service.PluginService
	storageContainer         *storage.Container
	secretsStore             secrets.Store
	postgresService          service.PostgresService
	runnersService           service.RunnersService
	containerRegistryService service.ContainerRegistryService
	imageVersions            service.ImageVersionsService
	settingsService          service.SettingsService
	dindService              service.DindService
	transferInService        service.TransferInService
	transferOutService       service.TransferOutService
	s3Service                service.S3Service
	couchdbService           service.CouchdbService
	clickhouseService        service.ClickhouseService
	redisService             service.RedisService
	haproxyService           service.HaproxyService
	webServerService         service.WebServerService
	networkService           service.NetworkService
	configResolver           service.ServiceConfigResolver
	addressBook              service.AddressBook
	provisioningService      service.ProvisioningService
	autoUpdateService        service.AutoUpdateService
	cronJobsService          service.CronJobsService
}

func New(
	ctx context.Context,
	nodeClients node_clients.NodeClients,
	clusterClients cluster_clients.ClusterClients,
	cfg config.Config,
	runtimeResolver container_runtime.RuntimeResolver,
	jobsEngine jobs.Engine,
	autoUpdateWorker autoupdate.Worker,
) (service.Services, error) {
	configService, err := configurator.New(clusterClients)
	if err != nil {
		return nil, rerrors.Wrap(err, "error initializing configurator")
	}

	settingsProvider := container_runtime.NewSettingsProvider(clusterClients.StateManager())

	cm := container_manager.New(
		nodeClients, runtimeResolver, clusterClients.StateManager(), settingsProvider,
		jobsEngine, time.Duration(cfg.Environment.TaskWorkerDrainTimeoutSeconds)*time.Second,
	)

	storageContainer := storage.NewStorageContainer(
		local_storage.New(nodeClients.Docker(), nodeClients.LocalStateManager(), cfg),
	)
	cm.SetVervonomiconStorage(storageContainer)

	autoUpdateService := autoupdate.New(
		ctx, nodeClients.Docker().Client(), jobsEngine, autoUpdateWorker, storageContainer, runtimeResolver)
	defaults := domain.Settings{
		IsAutoUpdateEnabled:          cfg.Environment.AutoUpdateIsEnabled,
		AutoUpdateCheckPeriodSeconds: int64(cfg.Environment.AutoUpdateCheckPeriodSeconds),
		SelfUpgradeTrack:             domain.SelfUpgradeTrackPatch,
	}
	settingsService := settings.New(clusterClients.StateManager(), nodeClients.Docker(), defaults, autoUpdateService)

	if cfg.Servers.MASTER != nil {
		settingsService.ConfigureDaemonConfig(cfg.Servers.MASTER.Port)
	}

	svc := plugins.New(storageContainer, autoUpdateService)
	secretsStore := secrets.New(storageContainer)

	addressBook := address_book.New(
		runtimeResolver, clusterClients.StateManager(), nodeClients.Docker(), clusterClients.Vpn(),
		clusterClients.Addresses(),
	)

	vervServices := verv_services.New(
		clusterClients.StateManager(), cm, nodeClients.Docker(), runtimeResolver,
		vervonomicon.NewImageSource(nodeClients, runtimeResolver),
		configService,
		addressBook,
	)

	state := clusterClients.StateManager()
	cronProvider, ok := state.(interface {
		CronJobs() storage.CronJobsStorage
	})

	if !ok {
		return nil, rerrors.Wrap(errCronStorageUnavailable)
	}

	localStatePath := cfg.Environment.LocalStatePath
	if localStatePath == "" {
		localStatePath = "/tmp/velez/private-keys.json"
	}

	diskCronStore := cronjobs.NewDiskStore(localStatePath)
	cronStore := func() cronjobs.Store {
		if state.IsClusterMode() {
			return cronProvider.CronJobs()
		}

		return diskCronStore
	}
	cronService := cronjobs.New(cronStore, cronjobs.NewExecutor(runtimeResolver), state.IsClusterMode)
	cronService.Start(ctx)
	vervServices.SetCronJobs(cronService)

	configResolver := configresolver.New(configService, clusterClients, runtimeResolver)

	sm := &ServiceManager{
		cronJobsService:  cronService,
		containerManager: cm,
		configurator:     configService,
		vervServices:     vervServices,

		docker:      nodeClients.Docker(),
		nodeService: nodes_service.New(clusterClients.StateManager()),

		pluginService:    svc,
		storageContainer: storageContainer,
		secretsStore:     secretsStore,
		// pgaas.New takes clusterClients.StateManager(), not storageContainer:
		// CreatePgInstance hands off to vervServices.CreateNewDeploy, which
		// reads/writes through clusterClients.StateManager() - the two only
		// converge onto the same Postgres-backed storage once this node joins
		// a Postgres cluster (see custom.go's InitServiceLayer), so pgaas's
		// own Services()/GetByName calls have to agree with CreateNewDeploy
		// from the start, not just after convergence.
		postgresService: pgaas.New(
			clusterClients.StateManager(), vervServices, secretsStore, jobsEngine, runtimeResolver, nodeClients.Docker(),
		),
		// runneraas.New takes clusterClients.StateManager(), for the same
		// reason pgaas.New does just above - see that comment.
		runnersService: runneraas.New(
			clusterClients.StateManager(), vervServices, secretsStore, jobsEngine, runtimeResolver,
		),
		// registryaas.New takes clusterClients.StateManager(), for the same
		// reason pgaas.New does just above - see that comment.
		containerRegistryService: registryaas.New(
			clusterClients.StateManager(), vervServices, secretsStore, jobsEngine, configResolver, runtimeResolver,
		),
		imageVersions:   image_versions.New(runtimeResolver, nodeClients.Docker().Client()),
		settingsService: settingsService,
		dindService: dinds.New(
			clusterClients.StateManager(), vervServices, jobsEngine, nodeClients.Docker(), secretsStore, runtimeResolver,
		),
		transferInService: transfer_in.New(
			clusterClients.StateManager(), runtimeResolver, nodeClients.TransferIO(), nodeClients.Docker(),
		),
		transferOutService: transfer_out.New(
			clusterClients.StateManager(), runtimeResolver, nodeClients.TransferIO(), nodeClients.Docker(),
		),
		s3Service: s3aas.New(
			clusterClients.StateManager(), vervServices, secretsStore, configResolver, jobsEngine, runtimeResolver,
			nodeClients.Docker(),
		),
		couchdbService: couchdbaas.New(
			clusterClients.StateManager(), vervServices, secretsStore, jobsEngine,
			runtimeResolver, clusterClients.Vpn(),
		),
		clickhouseService: clickhouseaas.New(
			clusterClients.StateManager(), vervServices, secretsStore, jobsEngine,
			runtimeResolver, clusterClients.Vpn(),
		),
		redisService: redisaas.New(
			clusterClients.StateManager(), vervServices, secretsStore, jobsEngine,
			runtimeResolver, nodeClients.Docker(), provisioning.New(jobsEngine), clusterClients.Vpn(),
		),
		haproxyService: haproxyaas.New(
			clusterClients.StateManager(), configResolver, jobsEngine, runtimeResolver, nodeClients.Docker(), secretsStore,
		),
		webServerService: webserveraas.New(clusterClients.StateManager(), jobsEngine, runtimeResolver, cronService),
		networkService: network_manager.New(
			runtimeResolver, clusterClients.Vpn(), clusterClients.StateManager(), storageContainer, jobsEngine,
		),
		configResolver: configResolver,
		addressBook:    addressBook,

		provisioningService: provisioning.New(jobsEngine),
		autoUpdateService:   autoUpdateService,
	}

	vervServices.SetDeclarativeResourceProvisioning(jobsEngine, sm.redisService, sm.clickhouseService)

	// TODO VERV-128
	// go handleConfigurationSubscription(configService, sm)

	return sm, nil
}

func (s *ServiceManager) VervServices() service.VervServicesService {
	return s.vervServices
}

func (s *ServiceManager) SmerdManager() service.ContainerService {
	return s.containerManager
}

func (s *ServiceManager) ConfigurationService() service.ConfigurationService {
	return s.configurator
}

func (s *ServiceManager) Docker() node_clients.Docker {
	return s.docker
}

func (s *ServiceManager) NodeService() service.NodeService {
	return s.nodeService
}

func (s *ServiceManager) PluginService() service.PluginService {
	return s.pluginService
}

func (s *ServiceManager) StorageContainer() *storage.Container {
	return s.storageContainer
}

func (s *ServiceManager) Secrets() secrets.Store {
	return s.secretsStore
}

func (s *ServiceManager) Postgres() service.PostgresService {
	return s.postgresService
}

func (s *ServiceManager) Runners() service.RunnersService {
	return s.runnersService
}

func (s *ServiceManager) ContainerRegistry() service.ContainerRegistryService {
	return s.containerRegistryService
}

func (s *ServiceManager) ImageVersions() service.ImageVersionsService {
	return s.imageVersions
}

func (s *ServiceManager) Settings() service.SettingsService {
	return s.settingsService
}

func (s *ServiceManager) Dinds() service.DindService {
	return s.dindService
}

func (s *ServiceManager) TransfersIn() service.TransferInService {
	return s.transferInService
}

func (s *ServiceManager) TransfersOut() service.TransferOutService {
	return s.transferOutService
}

func (s *ServiceManager) WebServer() service.WebServerService {
	return s.webServerService
}

func (s *ServiceManager) Haproxy() service.HaproxyService {
	return s.haproxyService
}

func (s *ServiceManager) S3() service.S3Service {
	return s.s3Service
}

func (s *ServiceManager) Couchdb() service.CouchdbService {
	return s.couchdbService
}

func (s *ServiceManager) Clickhouse() service.ClickhouseService {
	return s.clickhouseService
}

func (s *ServiceManager) Redis() service.RedisService {
	return s.redisService
}

func (s *ServiceManager) Networks() service.NetworkService {
	return s.networkService
}

func (s *ServiceManager) ConfigResolver() service.ServiceConfigResolver {
	return s.configResolver
}

func (s *ServiceManager) AddressBook() service.AddressBook {
	return s.addressBook
}

func (s *ServiceManager) Provisioning() service.ProvisioningService {
	return s.provisioningService
}

func (s *ServiceManager) AutoUpdate() service.AutoUpdateService {
	return s.autoUpdateService
}

func (s *ServiceManager) CronJobs() service.CronJobsService {
	return s.cronJobsService
}
