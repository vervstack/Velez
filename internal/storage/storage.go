package storage

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"go.vervstack.ru/Velez/internal/domain"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/deployments_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/jobs_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/plugins_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/transfers_queries"
)

//nolint:interfacebloat
type Storage interface {
	Nodes() NodesStorage
	Services() ServicesStorage
	Vervonomicons() VervonomiconStorage
	Deployments() DeploymentsStorage
	Plugins() PluginsStorage
	ServiceDependencies() ServiceDependenciesStorage
	ServiceResources() ServiceResourcesStorage
	Tasks() TasksStorage
	Jobs() JobsStorage
	Environments() EnvironmentsStorage
	Registries() RegistriesStorage
	ResourceBoxes() ResourceBoxesStorage
	Secrets() SecretsStorage
	PgInstances() PgInstancesStorage
	Runners() RunnersStorage
	RegistryInstances() RegistryInstancesStorage
	CouchdbInstances() CouchdbInstancesStorage
	Containers() ContainersStorage
	Settings() SettingsStorage
	Whitelist() WhitelistStorage
	DindInstances() DindInstancesStorage
	Transfers() TransfersStorage

	TxManager() Transactor

	// IsStatefull reports whether this backend is the real Postgres storage
	// (statefull/cluster mode) rather than the single-node/dev in-memory one.
	// Callers gate statefull-only features - e.g. picking a registry by
	// explicit id in SearchImages - on it.
	IsStatefull() bool
}

// Transactor runs fn as one atomic unit of work: postgres.Storage backs it
// with a real SQL transaction; local_storage.Storage backs it with a mutex
// critical section (it has no *sql.DB to open a transaction on). Both
// backends always return a non-nil Transactor, so callers never need to
// special-case a nil TxManager().
type Transactor interface {
	Execute(fn func(tx *sql.Tx) error) error
}

type VervonomiconStorage interface {
	Get(ctx context.Context, serviceName string) (map[string][]byte, error)
	Put(ctx context.Context, serviceName string, files map[string][]byte) error
	CompareAndSet(ctx context.Context, serviceName string, expected, replacement map[string][]byte) (bool, error)
}

type ServicesStorage interface {
	GetByName(ctx context.Context, name string) (domain.Service, error)
	UpsertService(ctx context.Context, name string, displayName string) error
	Delete(ctx context.Context, name string) error

	List(ctx context.Context, req domain.ListServicesReq) (domain.ServiceList, error)
}

type DeploymentsStorage interface {
	List(ctx context.Context, req domain.ListDeploymentsReq) ([]domain.Deployment, error)
	ListDeployments(ctx context.Context, req domain.ListDeploymentsReq) (domain.DeploymentList, error)

	deployments_queries.Querier
	WithTx(tx *sql.Tx) deployments_queries.Querier
}

type NodesStorage interface {
	GetOwnNodeId(ctx context.Context) (int32, error)
	InitNode(ctx context.Context, region string) error
	UpdateOnline(ctx context.Context, cpuPercent, memPercent float64, memUsedBytes, memTotalBytes uint64) error
	List(ctx context.Context, req domain.ListNodesReq) (domain.NodesList, error)
}

type PluginsStorage interface {
	ListPlugins(ctx context.Context) ([]domain.PluginBaseInfo, error)
	UpsertPlugin(ctx context.Context, arg plugins_queries.UpsertPluginParams) error
}

type ServiceDependenciesStorage interface {
	UpsertDependency(ctx context.Context, source, target, proto string) error
	GetDependencies(ctx context.Context, serviceName string) ([]domain.ServiceDependency, error)
	GetCallers(ctx context.Context, serviceName string) ([]domain.ServiceDependency, error)
	DeleteDependenciesOf(ctx context.Context, source string) error
	DeleteDependency(ctx context.Context, source, target string) error
}

type ServiceResourcesStorage interface {
	GetResources(ctx context.Context, serviceName string) ([]domain.BoundResource, error)
	UpsertResource(ctx context.Context, serviceName, resourceName, resourceType string) error
	DeleteResource(ctx context.Context, serviceName, resourceName string) error
}

type TasksStorage interface {
	tasks_queries.Querier
	WithTx(tx *sql.Tx) *tasks_queries.Queries

	// NotifyTaskCreated wakes every task worker subscribed via
	// SubscribeTaskCreated, in this process (local_storage) or in any process
	// on the same database (postgres).
	NotifyTaskCreated(ctx context.Context) error
	// SubscribeTaskCreated's channel receives a signal per wake (at most one
	// pending) and is closed when ctx is done.
	SubscribeTaskCreated(ctx context.Context) <-chan struct{}

	// EvictFinished drops DONE tasks that finished before finishedBefore and
	// returns their ids; FAILED tasks are kept for dismissal. A no-op where
	// task history is durable (postgres).
	EvictFinished(ctx context.Context, finishedBefore time.Time) ([]int64, error)
}

type JobsStorage interface {
	jobs_queries.Querier
	WithTx(tx *sql.Tx) *jobs_queries.Queries
}

// EnvironmentsStorage - CRUD over velez.environments.
//
// Implementations: internal/storage/environments.NewPg (postgres/cluster mode)
// and internal/storage/environments.NewStatic (in-memory, used by
// local_storage in single-node/dev mode and as a test double).
type EnvironmentsStorage interface {
	ListEnvironments(ctx context.Context) ([]domain.Environment, error)
	GetEnvironmentByID(ctx context.Context, id int64) (domain.Environment, error)
	GetEnvironmentByName(ctx context.Context, name string) (domain.Environment, error)
	CreateEnvironment(ctx context.Context, req domain.CreateEnvironmentReq) (domain.Environment, error)
	UpdateEnvironment(ctx context.Context, req domain.UpdateEnvironmentReq) (domain.Environment, error)
	DeleteEnvironment(ctx context.Context, id int64) error
}

// RegistriesStorage - CRUD over velez.registries.
//
// Implementations: internal/storage/registries.NewPg (postgres/cluster mode)
// and internal/storage/registries.NewStatic (in-memory, used by local_storage
// in single-node/dev mode).
type RegistriesStorage interface {
	ListRegistries(ctx context.Context) ([]domain.Registry, error)
	GetRegistryByID(ctx context.Context, id int64) (domain.Registry, error)
	CreateRegistry(ctx context.Context, req domain.CreateRegistryReq) (domain.Registry, error)
	UpdateRegistry(ctx context.Context, req domain.UpdateRegistryReq) (domain.Registry, error)
	DeleteRegistry(ctx context.Context, id int64) error

	// ClearDefaultRegistry unsets is_default on every row. Called by the
	// service layer, inside the same transaction as a Create/Update that sets
	// is_default = true, to enforce the single-default invariant (at most one
	// registry may be default). Not part of the spec draft interface - added
	// because the service needs to reach it through this interface to run it
	// tx-bound alongside Create/Update.
	ClearDefaultRegistry(ctx context.Context) error

	WithTx(tx *sql.Tx) RegistriesStorage
}

// ResourceBoxesStorage - reads over velez.resource_boxes, the sizing tiers
// docs/features/vervonomicon.md's "Boxes" section resolves app.box /
// resources[].box against. Structurally the same shape as
// internal/service/service_manager/vervonomicon.BoxLookup, declared
// separately here (rather than storage importing the service package) to
// keep storage -> service a one-way dependency.
//
// Implementations: internal/storage/postgres.Storage.ResourceBoxes()
// (postgres/cluster mode) and internal/storage/resource_boxes.NewStatic
// (in-memory, used by local_storage in single-node/dev mode, seeded with the
// same three builtin tiers the postgres migration seeds).
type ResourceBoxesStorage interface {
	GetBox(ctx context.Context, name string) (verv.Box, error)
	ListBoxes(ctx context.Context) ([]verv.Box, error)
}

// SecretsStorage - CRUD over velez.secrets, the deliberately poor fallback
// secret store described in docs/features/pgaas_and_registry_plugin.md
// section 1. Reachable only through internal/service/secrets.Store - nothing
// else may touch it directly.
//
// Implementations: internal/storage/secrets.NewPg (postgres/cluster mode)
// and internal/storage/secrets.NewStatic (in-memory, used by local_storage in
// single-node/dev mode).
type SecretsStorage interface {
	PutSecret(ctx context.Context, ref domain.SecretRef, value string) error
	GetSecret(ctx context.Context, ref domain.SecretRef) (string, error)
	DeleteSecret(ctx context.Context, ref domain.SecretRef) error
	// ListSecretRefs returns keys only - never values.
	ListSecretRefs(ctx context.Context, scope, owner string) ([]domain.SecretRef, error)
}

// PgInstancesStorage - CRUD over velez.pg_instances, the pg-specific
// satellite row for a Postgres-as-a-Service instance. See
// docs/features/pgaas_and_registry_plugin.md section 3.
//
// Implementations: internal/storage/pg_instances.NewPg (postgres/cluster
// mode) and internal/storage/pg_instances.NewStatic (in-memory, used by
// local_storage in single-node/dev mode).
type PgInstancesStorage interface {
	UpsertPgInstance(ctx context.Context, req domain.UpsertPgInstanceReq) (domain.PgInstance, error)
	GetPgInstanceByServiceID(ctx context.Context, serviceID int64) (domain.PgInstance, error)
	ListPgInstances(ctx context.Context) ([]domain.PgInstance, error)
	DeletePgInstance(ctx context.Context, serviceID int64) error
}

// RunnersStorage - CRUD over velez.runners, the runner-specific satellite row
// for a Runners-as-a-Service instance. Git-agnostic by design, mirroring
// PgInstancesStorage's division of responsibility.
//
// Implementations: internal/storage/runners.NewPg (postgres/cluster mode).
// The in-memory/single-node backend (mirroring
// internal/storage/local_storage's container-derived PgInstances()) is not
// yet implemented - next PR, once the service layer's env var naming for a
// runner container is decided.
type RunnersStorage interface {
	UpsertRunner(ctx context.Context, req domain.UpsertRunnerReq) (domain.Runner, error)
	GetRunnerByServiceID(ctx context.Context, serviceID int64) (domain.Runner, error)
	ListRunners(ctx context.Context) ([]domain.Runner, error)
	DeleteRunner(ctx context.Context, serviceID int64) error
	// SetRunnerBuildkit records whether a BuildKit daemon runs inside the
	// runner's DinD. Cluster mode only: single-node derives it from the
	// runner's config.toml, so its implementation is a no-op.
	SetRunnerBuildkit(ctx context.Context, serviceID int64, isBuildkitEnabled bool) error
}

// RegistryInstancesStorage - CRUD over velez.registry_instances, the
// registry-specific satellite row for a Container-Registry-as-a-Service
// instance. Mirrors PgInstancesStorage's division of responsibility: status,
// environment and image live on the underlying velez.services /
// deployment_specifications / deployments rows, never duplicated here.
//
// Implementations: internal/storage/registry_instances.NewPg (postgres/
// cluster mode) and internal/storage/local_storage's label-derived backend
// (single-node/dev mode).
type RegistryInstancesStorage interface {
	UpsertRegistryInstance(ctx context.Context, req domain.UpsertRegistryInstanceReq) (domain.RegistryInstance, error)
	GetRegistryInstanceByServiceID(ctx context.Context, serviceID int64) (domain.RegistryInstance, error)
	ListRegistryInstances(ctx context.Context) ([]domain.RegistryInstance, error)
	DeleteRegistryInstance(ctx context.Context, serviceID int64) error
}

// CouchdbInstancesStorage - CRUD over velez.couchdb_instances, the
// satellite table keyed by velez.services(id) for CouchDB-as-a-Service.
type CouchdbInstancesStorage interface {
	UpsertCouchdbInstance(ctx context.Context, req domain.UpsertCouchdbInstanceReq) (domain.CouchdbInstance, error)
	GetCouchdbInstanceByServiceID(ctx context.Context, serviceID int64) (domain.CouchdbInstance, error)
	ListCouchdbInstances(ctx context.Context) ([]domain.CouchdbInstance, error)
	DeleteCouchdbInstance(ctx context.Context, serviceID int64) error
}

// SettingsStorage - the node-wide singleton velez.settings row.
//
// Implementations: internal/storage/settings.NewPg (postgres/cluster mode)
// and internal/storage/local_storage's local-state-backed storage
// (single-node/dev mode).
type SettingsStorage interface {
	GetSettings(ctx context.Context) (domain.StoredSettings, error)
	UpdateSettings(ctx context.Context, req domain.UpdateSettingsReq) (domain.StoredSettings, error)
}

// WhitelistStorage - the user-extendable list of image repositories allowed to run with elevated access
// (velez.whitelisted_images). Built-in entries live in code, not here.
//
// Implementations: internal/storage/settings.NewPgWhitelist (postgres/cluster mode) and
// internal/storage/local_storage's no-op backend (single-node/dev mode: Velez is stateless there, the allowance
// is the container's elevated-access label).
type WhitelistStorage interface {
	List(ctx context.Context) ([]domain.WhitelistedImage, error)
	// Add stores the repository; isAdded is false when it was already whitelisted (or storage keeps nothing).
	Add(ctx context.Context, repository string) (id uuid.UUID, isAdded bool, err error)
	Remove(ctx context.Context, id uuid.UUID) error
	RemoveByRepository(ctx context.Context, repository string) error
}

// DindInstancesStorage - CRUD over velez.dind_instances, the dind-specific
// satellite row for a Docker-in-Docker service.
//
// Implementations: internal/storage/dind_instances.NewPg (postgres/cluster
// mode) and internal/storage/local_storage's label-derived backend
// (single-node/dev mode).
type DindInstancesStorage interface {
	UpsertDindInstance(ctx context.Context, req domain.UpsertDindInstanceReq) (domain.DindInstance, error)
	GetDindInstanceByServiceId(ctx context.Context, serviceId int64) (domain.DindInstance, error)
	ListDindInstances(ctx context.Context) ([]domain.DindInstance, error)
	DeleteDindInstance(ctx context.Context, serviceId int64) error
}

// TransfersStorage - velez.transfers history and velez.transfer_tokens, the
// single-use tokens a target Velez issues to accept an incoming transfer.
//
// Implementations: internal/storage/transfers.NewPg (postgres/cluster mode)
// and internal/storage/local_storage's in-memory backend (single-node/dev
// mode, history is lost on restart).
type TransfersStorage interface {
	CreateToken(ctx context.Context, tokenHash string, expiresAt time.Time) error
	ConsumeToken(ctx context.Context, tokenHash string) (isConsumed bool, err error)
	InsertTransfer(ctx context.Context, transfer domain.Transfer) (domain.Transfer, error)
	GetTransfer(ctx context.Context, id uuid.UUID) (sql.Null[domain.Transfer], error)
	UpdateProgress(ctx context.Context, id uuid.UUID, totalBytes, doneBytes int64) error
	Finish(ctx context.Context, id uuid.UUID, status transfers_queries.VelezTransferStatus, errMessage string) error
	List(ctx context.Context) ([]domain.Transfer, error)
	FailRunning(ctx context.Context) error
}

type ContainersStorage interface {
	containers_queries.Querier
	ListByNode(
		ctx context.Context, nodeId int32, environment string,
	) ([]containers_queries.ListContainersByNodeEnvironmentRow, error)
	ListObservedContainers(ctx context.Context, environment string) ([]containers_queries.ListObservedContainersRow, error)
	WithTx(tx *sql.Tx) ContainersStorage
}
