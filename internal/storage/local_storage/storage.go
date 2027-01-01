package local_storage

import (
	"os"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/observability_config"
	"go.vervstack.ru/Velez/internal/storage/resource_boxes"
)

const (
	// allEnvironments is the empty Docker.ListContainers suffix - these
	// docker-backed views are node-wide (every service/dependency/resource on this
	// node, regardless of which environment owns it), so they deliberately don't
	// scope by labels.SuffixLabel.
	allEnvironments = ""

	// boolLabelValue is the presence-marker value shared by every boolean
	// Docker label this package queries by (PgaasInstanceLabel,
	// RunnerInstanceLabel) - the label's presence is the signal, its value
	// is never otherwise inspected.
	boolLabelValue = "true"
)

type localStorage struct {
	nodes             *nodes
	services          *dockerServices
	vervonomicons     storage.VervonomiconStorage
	deployments       *deployments
	plugins           *dockerPluginsStorage
	serviceDeps       *dockerServiceDepsStorage
	serviceResources  *dockerServiceResourcesStorage
	tasks             *tasks
	jobs              *jobs
	environments      storage.EnvironmentsStorage
	registries        storage.RegistriesStorage
	resourceBoxes     storage.ResourceBoxesStorage
	secrets           storage.SecretsStorage
	pgInstances       storage.PgInstancesStorage
	runners           storage.RunnersStorage
	registryInstances storage.RegistryInstancesStorage
	couchdbInstances  storage.CouchdbInstancesStorage
	settings          storage.SettingsStorage
	whitelist         storage.WhitelistStorage
	dindInstances     storage.DindInstancesStorage
	transfers         storage.TransfersStorage
	observability     storage.ObservabilityStorage
}

func New(containerAPI node_clients.Docker, stateManager node_clients.StateManager, cfg config.Config) storage.Storage {
	region := cfg.Environment.NodeRegion
	if region == "" {
		hostname, err := os.Hostname()
		if err == nil {
			region = hostname
		}
	}

	vervonomicons := newVervonomiconStorage(cfg.Environment.LocalStatePath)
	services := newServicesStorage(containerAPI)

	services.vervonomicons = vervonomicons

	return &localStorage{
		vervonomicons:    vervonomicons,
		nodes:            newNodesStorage(containerAPI, region),
		services:         services,
		deployments:      newDeploymentsStorage(containerAPI),
		plugins:          newPluginsStorage(containerAPI),
		serviceDeps:      newServiceDepsStorage(containerAPI),
		serviceResources: newServiceResourcesStorage(containerAPI),
		tasks:            newTasksStorage(),
		jobs:             newJobsStorage(),
		// Single-node/dev mode has no velez.environments table, so the
		// in-memory storage is seeded from config to mirror what the
		// migrations seed in cluster mode.
		environments: environments.NewStatic(cfg.Environment.Environments, cfg.Environment.ContainerSuffix),
		// Single-node/dev mode has no velez.registries table either - registry
		// instances are read back from their containers, see registries.go.
		registries: newRegistriesStorage(containerAPI),
		// Single-node/dev mode has no velez.resource_boxes table either -
		// see resource_boxes.NewStatic.
		resourceBoxes: resource_boxes.NewStatic(),
		// Single-node/dev mode has no velez.secrets / velez.pg_instances
		// tables: a pgaas instance's generated password and facts are read
		// back from its labelled container instead - see secrets.go and
		// pg_instances.go in this package.
		secrets:     newSecretsStorageWithStatePath(containerAPI, cfg.Environment.LocalStatePath),
		pgInstances: newPgInstancesStorage(containerAPI),
		// Single-node/dev mode has no velez.runners table either - a running
		// container labelled labels.RunnerInstanceLabel is the system of
		// record instead, mirroring pgInstances above - see runners.go.
		runners: newRunnersStorage(containerAPI),
		// Single-node/dev mode has no velez.registry_instances table either -
		// a running container labelled labels.RegistryaasInstanceLabel is the
		// system of record instead, mirroring runners above - see
		// registry_instances.go.
		registryInstances: newRegistryInstancesStorage(containerAPI),
		couchdbInstances:  newCouchdbInstancesStorage(containerAPI),
		// Single-node/dev mode has no velez.settings table - the toggles are
		// persisted in the local state file, see settings.go.
		settings: newSettingsStorage(stateManager),
		// Single-node/dev mode keeps no image whitelist - see whitelist.go.
		whitelist: newWhitelistStorage(),
		// Single-node/dev mode has no velez.dind_instances table either - a
		// running container labelled labels.DindInstanceLabel is the system
		// of record instead - see dind_instances.go.
		dindInstances: newDindInstancesStorage(containerAPI),
		// Single-node/dev mode keeps transfer history in memory only.
		transfers:     newTransfersStorage(),
		observability: observability_config.NewLocal(stateManager),
	}
}

// IsStatefull is always false: local_storage is the single-node/dev
// in-memory backend, not Postgres.
func (l *localStorage) IsStatefull() bool {
	return false
}

func (l *localStorage) Nodes() storage.NodesStorage {
	return l.nodes
}

func (l *localStorage) Services() storage.ServicesStorage {
	return l.services
}

func (l *localStorage) Vervonomicons() storage.VervonomiconStorage {
	return l.vervonomicons
}

func (l *localStorage) Deployments() storage.DeploymentsStorage {
	return l.deployments
}

func (l *localStorage) Plugins() storage.PluginsStorage {
	return l.plugins
}

func (l *localStorage) ServiceDependencies() storage.ServiceDependenciesStorage {
	return l.serviceDeps
}

func (l *localStorage) ServiceResources() storage.ServiceResourcesStorage {
	return l.serviceResources
}

func (l *localStorage) Tasks() storage.TasksStorage {
	return l.tasks
}

func (l *localStorage) Jobs() storage.JobsStorage {
	return l.jobs
}

func (l *localStorage) Environments() storage.EnvironmentsStorage {
	return l.environments
}

func (l *localStorage) Registries() storage.RegistriesStorage {
	return l.registries
}

func (l *localStorage) ResourceBoxes() storage.ResourceBoxesStorage {
	return l.resourceBoxes
}

func (l *localStorage) Secrets() storage.SecretsStorage {
	return l.secrets
}

func (l *localStorage) PgInstances() storage.PgInstancesStorage {
	return l.pgInstances
}

func (l *localStorage) Runners() storage.RunnersStorage {
	return l.runners
}

func (l *localStorage) RegistryInstances() storage.RegistryInstancesStorage {
	return l.registryInstances
}

func (l *localStorage) CouchdbInstances() storage.CouchdbInstancesStorage {
	return l.couchdbInstances
}

func (l *localStorage) Observability() storage.ObservabilityStorage {
	return l.observability
}

func (l *localStorage) Settings() storage.SettingsStorage {
	return l.settings
}

func (l *localStorage) Whitelist() storage.WhitelistStorage {
	return l.whitelist
}

func (l *localStorage) DindInstances() storage.DindInstancesStorage {
	return l.dindInstances
}

func (l *localStorage) Transfers() storage.TransfersStorage {
	return l.transfers
}

// TxManager returns l.deployments itself as the Transactor: single-node/dev
// mode has no real *sql.DB to open a transaction on, so the critical section
// is a mutex instead - and it has to be deployments' own mutex (not an
// independent one) so a composite write run through it genuinely excludes
// deployments.List()/ListDeployments() for its duration. See deployments.go's
// Execute for the lock-sharing mechanics.
func (l *localStorage) TxManager() storage.Transactor {
	return l.deployments
}

func (l *localStorage) Containers() storage.ContainersStorage {
	return &containers{}
}
