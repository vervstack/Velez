package postgres

import (
	"database/sql"
	"errors"

	"github.com/lib/pq"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/sqldb"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/containers"
	"go.vervstack.ru/Velez/internal/storage/couchdb_instances"
	"go.vervstack.ru/Velez/internal/storage/dind_instances"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/observability_config"
	"go.vervstack.ru/Velez/internal/storage/pg_instances"
	service_resources_queries "go.vervstack.ru/Velez/internal/storage/postgres/generated/service_resources_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/services_queries"
	"go.vervstack.ru/Velez/internal/storage/registries"
	"go.vervstack.ru/Velez/internal/storage/registry_instances"
	"go.vervstack.ru/Velez/internal/storage/runners"
	"go.vervstack.ru/Velez/internal/storage/secrets"
	"go.vervstack.ru/Velez/internal/storage/settings"
	"go.vervstack.ru/Velez/internal/storage/transfers"
)

type Storage struct {
	cronJobsStorage            storage.CronJobsStorage
	nodeStorage                *nodeStorage
	servicesStorage            *servicesStorage
	vervonomiconStorage        storage.VervonomiconStorage
	deploymentsStorage         *deploymentsStorage
	pluginsStorage             *pluginsStorage
	serviceDependenciesStorage *serviceDependenciesStorage
	serviceResourcesStorage    *serviceResourcesStorage
	tasksStorage               *tasksStorage
	jobsStorage                *jobsStorage
	environmentsStorage        storage.EnvironmentsStorage
	registriesStorage          storage.RegistriesStorage
	resourceBoxesStorage       *resourceBoxesStorage
	secretsStorage             storage.SecretsStorage
	pgInstancesStorage         storage.PgInstancesStorage
	runnersStorage             storage.RunnersStorage
	registryInstancesStorage   storage.RegistryInstancesStorage
	couchdbInstancesStorage    storage.CouchdbInstancesStorage
	containersStorage          storage.ContainersStorage
	settingsStorage            storage.SettingsStorage
	whitelistStorage           storage.WhitelistStorage
	dindInstancesStorage       storage.DindInstancesStorage
	transfersStorage           storage.TransfersStorage
	networksStorage            storage.NetworksStorage
	observabilityStorage       storage.ObservabilityStorage

	txManager *sqldb.TxManager
}

type Option func(*Storage)

func WithDefaultSuffix(suffix string) Option {
	return func(s *Storage) { s.environmentsStorage = environments.NewDefault(suffix) }
}

func New(db *sql.DB, dsn string, opts ...Option) *Storage {
	st := &Storage{
		vervonomiconStorage: newVervonomiconStorage(db),
		cronJobsStorage:     newCronJobsStorage(db),
		nodeStorage:         newNodeStorage(db),
		servicesStorage: &servicesStorage{
			conn:            db,
			querier:         services_queries.New(db),
			resourceQuerier: service_resources_queries.New(db),
		},

		deploymentsStorage:         newDeploymentsStorage(db),
		pluginsStorage:             newPluginsStorage(db),
		serviceDependenciesStorage: newServiceDependenciesStorage(db),
		serviceResourcesStorage:    newServiceResourcesStorage(db),
		tasksStorage:               newTasksStorage(db, dsn),
		jobsStorage:                newJobsStorage(db),
		environmentsStorage:        environments.NewDefault(""),
		registriesStorage:          registries.NewPg(db),
		resourceBoxesStorage:       newResourceBoxesStorage(db),
		secretsStorage:             secrets.NewPg(db),
		pgInstancesStorage:         pg_instances.NewPg(db),
		runnersStorage:             runners.NewPg(db),
		registryInstancesStorage:   registry_instances.NewPg(db),
		couchdbInstancesStorage:    couchdb_instances.NewPg(db),
		containersStorage:          containers.NewPg(db),
		settingsStorage:            settings.NewPg(db),
		whitelistStorage:           settings.NewPgWhitelist(db),
		dindInstancesStorage:       dind_instances.NewPg(db),
		transfersStorage:           transfers.NewPg(db),
		networksStorage:            newNetworksStorage(db),
		observabilityStorage:       observability_config.NewPg(db),
		txManager:                  sqldb.NewTxManager(db),
	}

	for _, opt := range opts {
		opt(st)
	}

	return st
}

// IsStatefull is always true: this backend is Postgres.
func (s *Storage) IsStatefull() bool {
	return true
}

func (s *Storage) Nodes() storage.NodesStorage {
	return s.nodeStorage
}

func (s *Storage) Services() storage.ServicesStorage {
	return s.servicesStorage
}

func (s *Storage) Vervonomicons() storage.VervonomiconStorage {
	return s.vervonomiconStorage
}

func (s *Storage) Deployments() storage.DeploymentsStorage {
	return s.deploymentsStorage
}

func (s *Storage) Plugins() storage.PluginsStorage {
	return s.pluginsStorage
}

func (s *Storage) ServiceDependencies() storage.ServiceDependenciesStorage {
	return s.serviceDependenciesStorage
}

func (s *Storage) ServiceResources() storage.ServiceResourcesStorage {
	return s.serviceResourcesStorage
}

func (s *Storage) Tasks() storage.TasksStorage {
	return s.tasksStorage
}

func (s *Storage) Jobs() storage.JobsStorage {
	return s.jobsStorage
}

func (s *Storage) Environments() storage.EnvironmentsStorage {
	return s.environmentsStorage
}

func (s *Storage) Registries() storage.RegistriesStorage {
	return s.registriesStorage
}

// ResourceBoxes exposes velez.resource_boxes lookups for
// internal/service/service_manager/vervonomicon.BoxResolver.
func (s *Storage) ResourceBoxes() storage.ResourceBoxesStorage {
	return s.resourceBoxesStorage
}

func (s *Storage) Secrets() storage.SecretsStorage {
	return s.secretsStorage
}

func (s *Storage) PgInstances() storage.PgInstancesStorage {
	return s.pgInstancesStorage
}

func (s *Storage) Runners() storage.RunnersStorage {
	return s.runnersStorage
}

func (s *Storage) RegistryInstances() storage.RegistryInstancesStorage {
	return s.registryInstancesStorage
}

func (s *Storage) CouchdbInstances() storage.CouchdbInstancesStorage {
	return s.couchdbInstancesStorage
}

func (s *Storage) Observability() storage.ObservabilityStorage {
	return s.observabilityStorage
}

func (s *Storage) Settings() storage.SettingsStorage {
	return s.settingsStorage
}

func (s *Storage) Whitelist() storage.WhitelistStorage {
	return s.whitelistStorage
}

func (s *Storage) DindInstances() storage.DindInstancesStorage {
	return s.dindInstancesStorage
}

func (s *Storage) Transfers() storage.TransfersStorage {
	return s.transfersStorage
}

func (s *Storage) Networks() storage.NetworksStorage {
	return s.networksStorage
}

func (s *Storage) TxManager() storage.Transactor {
	return s.txManager
}

func wrapPgErr(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, sql.ErrNoRows) {
		return rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	var pgErr *pq.Error

	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" { // unique_violation
			return errors.Join(user_errors.ErrStorageAlreadyExists, err)
		}
	}

	return rerrors.Wrap(err)
}

func closeRows(rows *sql.Rows) {
	err := rows.Close()
	if err != nil {
		log.Error().
			Err(err).
			Msg("error closing rows")
	}
}

func (s *Storage) Containers() storage.ContainersStorage {
	return s.containersStorage
}

func (s *Storage) CronJobs() storage.CronJobsStorage {
	return s.cronJobsStorage
}
