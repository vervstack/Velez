package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.redsock.ru/evon"
	"go.vervstack.ru/matreshka/pkg/matreshka"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/storage"
)

//nolint:interfacebloat
type Services interface {
	SmerdManager() ContainerService
	ConfigurationService() ConfigurationService

	Docker() node_clients.Docker

	VervServices() VervServicesService
	NodeService() NodeService
	PluginService() PluginService
	StorageContainer() *storage.Container
	Secrets() secrets.Store
	Postgres() PostgresService
	Runners() RunnersService
	ContainerRegistry() ContainerRegistryService
	ImageVersions() ImageVersionsService
	Settings() SettingsService
	Dinds() DindService
	TransfersIn() TransferInService
	TransfersOut() TransferOutService
	S3() S3Service
	Couchdb() CouchdbService
	Clickhouse() ClickhouseService
	Redis() RedisService
	Haproxy() HaproxyService
	WebServer() WebServerService
	Networks() NetworkService
	ConfigResolver() ServiceConfigResolver
	AddressBook() AddressBook
	Provisioning() ProvisioningService
	AutoUpdate() AutoUpdateService
	CronJobs() CronJobsService
}

// RedisService - Redis-as-a-Service instances and their topology. List never returns passwords.
type RedisService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateRedisInstance_Request,
	) (*velez_api.CreateRedisInstance_Response, error)
	EnsureInstance(
		ctx context.Context, req *velez_api.CreateRedisInstance_Request,
	) (*velez_api.CreateRedisInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListRedisInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropRedisInstance_Response, error)
	GetInstanceCredentials(ctx context.Context, name string) (*velez_api.GetRedisInstanceCredentials_Response, error)
	AddNode(ctx context.Context, req *velez_api.AddRedisNode_Request) (*velez_api.AddRedisNode_Response, error)
	GetTopology(ctx context.Context, name string) (*velez_api.GetRedisTopology_Response, error)
}

type CronJobsService interface {
	CreateCronJob(ctx context.Context, req *velez_api.CreateCronJob_Request) (*velez_api.CreateCronJob_Response, error)
	ListCronJobs(ctx context.Context, req *velez_api.ListCronJobs_Request) (*velez_api.ListCronJobs_Response, error)
	GetCronJob(ctx context.Context, req *velez_api.GetCronJob_Request) (*velez_api.GetCronJob_Response, error)
	DeleteCronJob(ctx context.Context, req *velez_api.DeleteCronJob_Request) (*velez_api.DeleteCronJob_Response, error)
	RunCronJob(ctx context.Context, req *velez_api.RunCronJob_Request) (*velez_api.RunCronJob_Response, error)
	Upsert(ctx context.Context, job *velez_api.CronJob) error
}

//nolint:interfacebloat
type ContainerService interface {
	ListSmerds(ctx context.Context, req *velez_api.ListSmerds_Request) (*velez_api.ListSmerds_Response, error)
	DropSmerds(ctx context.Context, req *velez_api.DropSmerd_Request) (*velez_api.DropSmerd_Response, error)
	StartContainer(ctx context.Context, id, environment string) error
	StopContainer(ctx context.Context, id, environment string) error
	RestartContainer(ctx context.Context, id, environment string) error
	InspectSmerd(ctx context.Context, environment, contID string) (*velez_api.Smerd, error)
	ListContainers(ctx context.Context, req *velez_api.ListContainers_Request) (*velez_api.ListContainers_Response, error)
	ListLiveContainers(
		ctx context.Context, req *velez_api.ListContainers_Request,
	) (*velez_api.ListContainers_Response, error)
	GetContainer(ctx context.Context, req *velez_api.GetContainer_Request) (*velez_api.DockerContainer, error)
	WatchContainerLogs(
		ctx context.Context,
		req *velez_api.WatchContainerLogs_Request,
		send func(*velez_api.WatchContainerLogs_Response) error,
	) error
	FinishOnboarding(
		ctx context.Context, req *velez_api.FinishOnboarding_Request,
	) (*velez_api.FinishOnboarding_Response, error)

	PreviewRegisterContainer(
		ctx context.Context, req *velez_api.PreviewRegisterContainer_Request,
	) (*velez_api.PreviewRegisterContainer_Response, error)

	ConnectToNetwork(ctx context.Context, req domain.Connection) error
	DisconnectFromNetwork(ctx context.Context, req domain.Connection) error

	// SelfRedeploy hands Velez's own redeploy to a swapper container: pulls
	// the image (empty = re-pull the current one) and starts a velez-swapper
	// container against the target Velez container identified by
	// targetContainerId. The transport layer drains the jobs engine and
	// rejects binary-mode nodes before reaching here.
	SelfRedeploy(ctx context.Context, image, targetContainerId string) error
}

type NetworkService interface {
	GetStatus(
		ctx context.Context, req *velez_api.GetNetworkStatus_Request,
	) (*velez_api.GetNetworkStatus_Response, error)
	ListNetworks(ctx context.Context, req *velez_api.ListNetworks_Request) (*velez_api.ListNetworks_Response, error)
	GetNetwork(ctx context.Context, req *velez_api.GetNetwork_Request) (*velez_api.GetNetwork_Response, error)
	CreateNetwork(ctx context.Context, req *velez_api.CreateNetwork_Request) (*velez_api.CreateNetwork_Response, error)
	DeleteNetwork(ctx context.Context, req *velez_api.DeleteNetwork_Request) (*velez_api.DeleteNetwork_Response, error)
	ConnectContainer(
		ctx context.Context, req *velez_api.ConnectContainer_Request,
	) (*velez_api.ConnectContainer_Response, error)
	DisconnectContainer(
		ctx context.Context, req *velez_api.DisconnectContainer_Request,
	) (*velez_api.DisconnectContainer_Response, error)
}

type ImageVersionsService interface {
	ListContainerImageVersions(
		ctx context.Context, req *velez_api.ListContainerImageVersions_Request,
	) (*velez_api.ListContainerImageVersions_Response, error)
}

// VervonomiconSource reads the raw .verv/ descriptor files out of a
// service's image. Declared here where it's consumed (verv_services) rather
// than next to its implementation -
// internal/service/service_manager/vervonomicon.ImageSource.
type VervonomiconSource interface {
	Read(ctx context.Context, serviceName, imageName string) (map[string][]byte, error)
}

type ConfigurationService interface {
	GetVervFromApi(ctx context.Context, meta domain.ConfigMeta) (matreshka.AppConfig, error)
	GetEnvFromApi(ctx context.Context, meta domain.ConfigMeta) (*evon.Node, error)
	UpdateConfig(ctx context.Context, config domain.AppConfig) error
	GetPlainFromApi(ctx context.Context, meta domain.ConfigMeta) ([]byte, error)

	SubscribeOnChanges(serviceNames ...string) error
	UnsubscribeFromChanges(serviceNames ...string) error
	GetUpdates() <-chan domain.ConfigurationPatch
}

// VervServicesService provides API for operations over Verv Services.
// TODO
//
//nolint:interfacebloat
type VervServicesService interface {
	Get(ctx context.Context, r domain.GetServiceReq) (domain.Service, error)
	CreateNewDeploy(ctx context.Context, request domain.CreateDeployReq) error
	UpgradeDeploy(ctx context.Context, request domain.UpgradeDeployReq) error
	SetServiceProxy(ctx context.Context, request domain.SetServiceProxyReq) error
	List(ctx context.Context, req domain.ListServicesReq) (domain.ServiceList, error)
	ListDeployments(ctx context.Context, req domain.ListDeploymentsReq) (domain.DeploymentList, error)
	StopService(ctx context.Context, name, environment string) error
	RestartService(ctx context.Context, name, environment string) error
	Remove(ctx context.Context, req domain.RemoveServiceReq) error

	GetServiceMetrics(ctx context.Context, serviceName, environment string) (domain.ServiceMetrics, error)
	GetServiceResources(ctx context.Context, serviceName string) ([]domain.BoundResource, error)
	GetServiceGraph(ctx context.Context, serviceName string) (domain.ServiceGraph, error)
	GetServiceEnvironments(ctx context.Context, serviceName string) ([]domain.ServiceEnvironment, error)

	// Environment management (velez.environments). NOTE: domain.Environment is
	// a deployment environment - unrelated to domain.ServiceEnvironment above,
	// which is a per-service dashboard status projection.
	GetEnvironment(ctx context.Context, name string) (domain.Environment, error)

	// ResolveEnvironmentSuffix maps an environment name (what callers pass on
	// the wire) to the suffix used for Docker naming/labels. Also the
	// validation entry point for the `environment` request field.
	ResolveEnvironmentSuffix(ctx context.Context, name string) (string, error)

	// IsStatefull reports whether this node runs against a real Postgres
	// backend (statefull/cluster mode) rather than the single-node/dev
	// in-memory one. Transport gates statefull-only features - e.g. picking a
	// registry by explicit id in SearchImages - on it.
	IsStatefull() bool

	// Registry management (velez.registries) - container image registries
	// (Docker Hub, generic v2) used by SearchImages.
	ListRegistries(ctx context.Context) ([]domain.Registry, error)
	GetRegistry(ctx context.Context, id int64) (domain.Registry, error)
	CreateRegistry(ctx context.Context, req domain.CreateRegistryReq) (domain.Registry, error)
	UpdateRegistry(ctx context.Context, req domain.UpdateRegistryReq) (domain.Registry, error)
	DeleteRegistry(ctx context.Context, req domain.DeleteRegistryReq) error

	// Vervonomicon declarative deployment (docs/features/vervonomicon.md).
	GetVervonomicon(ctx context.Context, req domain.GetVervonomiconReq) (domain.VervonomiconResult, error)
	BuildVervonomicon(ctx context.Context, req domain.GetVervonomiconReq) (domain.VervonomiconResult, error)
	CreateDeployFromVervonomicon(ctx context.Context, req domain.CreateDeployFromVervonomiconReq) error
}

type NodeService interface {
	ListNodes(ctx context.Context, req domain.ListNodesReq) (domain.NodesList, error)
}

type PluginService interface {
	ListPlugins(ctx context.Context) (*velez_api.ListPlugins_Response, error)
}

// PostgresService provides Postgres-as-a-Service: a PG instance is a normal
// Velez service, deployed through the ordinary VervServicesService
// .CreateNewDeploy path from the builtin postgres vervonomicon descriptor -
// see docs/features/pgaas_and_registry_plugin.md section 3.
type PostgresService interface {
	ListPgInstances(ctx context.Context, req domain.ListPgInstancesReq) (domain.PgInstanceList, error)
	CreatePgInstance(ctx context.Context, req domain.CreatePgInstanceReq) error
	ReplicatePgDatabase(ctx context.Context, req domain.ReplicatePgDatabaseReq) (string, error)
	EnablePgReplication(ctx context.Context, name string) error
	SetupPgReplication(ctx context.Context, req domain.SetupPgReplicationReq) error
	ChangePgMaster(ctx context.Context, req domain.ChangePgMasterReq) error
	GetPgReplicationStatus(ctx context.Context, name string) (domain.PgReplicationStatus, error)
	DropPgInstance(ctx context.Context, name string) error
	// GetPgInstanceCredentials is the only PostgresService operation that
	// resolves a secret_ref to its plaintext value.
	// requestHost is the bare hostname the caller reached Velez on; "" when unknown.
	GetPgInstanceCredentials(
		ctx context.Context, name, requestHost string,
	) (domain.PgInstanceCredentials, error)
}

// RunnersService provides Runners-as-a-Service: git-agnostic self-hosted CI
// runner provisioning - see runners_api.proto's RunnersAPI. GitHub Actions is
// the first provider; others are added as new runneraas.Provider
// implementations, never as contract changes.
//
//nolint:interfacebloat // one method per RunnersAPI RPC; splitting would only scatter the transport mapping
type RunnersService interface {
	ListRunners(ctx context.Context, req domain.ListRunnersReq) (domain.RunnerList, error)
	CreateRunner(ctx context.Context, req domain.CreateRunnerReq) error
	// ValidateRunnerCredentials pre-flights runner credentials (GitHub only
	// for now) by minting a registration token with the submitted token, so
	// a bad token fails inline instead of minutes later inside the
	// create_runner task.
	ValidateRunnerCredentials(ctx context.Context, req domain.ValidateRunnerCredentialsReq) error
	DropRunner(ctx context.Context, name string) error
	// ReregisterRunner re-runs registration against the runner's existing
	// container without minting a new token or deploying a new container.
	ReregisterRunner(ctx context.Context, name string) error
	// GetRunnerCredentials is the only RunnersService operation that
	// resolves a secret_ref to its plaintext value.
	GetRunnerCredentials(ctx context.Context, name string) (domain.RunnerCredentials, error)
	// GetRunnerConfig reads the runner's currently stored provider config.
	GetRunnerConfig(ctx context.Context, name string) (domain.RunnerConfig, error)
	// UpdateRunnerConfig persists new provider config values without
	// applying them - see domain.UpdateRunnerConfigResult's doc comment.
	UpdateRunnerConfig(ctx context.Context, req domain.UpdateRunnerConfigReq) (domain.UpdateRunnerConfigResult, error)
	// RedeployRunner recreates the runner's container, overlaying its
	// currently stored docker_socket_address as DOCKER_HOST.
	RedeployRunner(ctx context.Context, name string) error
	// SetRunnerProxy applies the proxy to the named service when it is a runner, keeping its
	// DOCKER_HOST and DinD network, and reports isRunner=false (doing nothing) otherwise.
	SetRunnerProxy(ctx context.Context, request domain.SetServiceProxyReq) (isRunner bool, err error)
	// SetRunnerBuildkit enqueues the set_runner_buildkit task that adds or
	// removes the runner's BuildKit sidecar and returns the task id.
	SetRunnerBuildkit(ctx context.Context, name string, isBuildkitEnabled bool) (string, error)
}

// ContainerRegistryService provides Container-Registry-as-a-Service: a
// registry instance is a normal Velez service (plus an optional UI sidecar
// service), deployed through the ordinary VervServicesService.CreateNewDeploy
// path from the builtin registry/registry_ui vervonomicon descriptors - see
// docs/features/pgaas_and_registry_plugin.md section 4. Unlike PostgresService,
// CreateRegistryInstance is multi-step and runs through the jobs engine
// rather than calling CreateNewDeploy directly - it only enqueues the task
// and returns, it never waits for a terminal status; callers watch progress
// through TasksApi.WatchTask(name, jobs.CreateRegistryInstanceAction) and
// refetch ListRegistryInstances once it reaches DONE.
type ContainerRegistryService interface {
	ListRegistryInstances(
		ctx context.Context, req domain.ListRegistryInstancesReq,
	) (domain.RegistryInstanceList, error)
	CreateRegistryInstance(ctx context.Context, req domain.CreateRegistryInstanceReq) error
	DropRegistryInstance(ctx context.Context, name string) error
	// GetRegistryInstanceCredentials is the only ContainerRegistryService
	// operation that resolves a secret_ref to its plaintext value.
	GetRegistryInstanceCredentials(ctx context.Context, name string) (domain.RegistryInstanceCredentials, error)
}

type SettingsService interface {
	ListResourceBoxes(ctx context.Context) ([]vervonomicon.Box, error)
	GetSettings(ctx context.Context) (domain.Settings, error)
	UpdateSettings(ctx context.Context, req domain.UpdateSettingsReq) (domain.Settings, error)
	GetSysboxStatus(ctx context.Context) (domain.SysboxStatus, error)
	RunSysboxSmokeTest(ctx context.Context) (domain.SysboxSmokeTestResult, error)
	// ListWhitelistedImages returns the built-in whitelist first, then the user-added entries.
	ListWhitelistedImages(ctx context.Context) ([]domain.WhitelistedImageEntry, error)
	RemoveWhitelistedImage(ctx context.Context, id string) error
	GetDaemonConfig(ctx context.Context) (domain.DaemonConfig, error)
	SetupDaemonConfig(ctx context.Context) error
	SaveDaemonConfig(ctx context.Context, content string) (string, error)
}

type ProvisioningService interface {
	List(ctx context.Context, actions ...string) ([]domain.ProvisioningTask, error)
	Dismiss(ctx context.Context, entityId, action string) error
}

type AutoUpdateService interface {
	ApplySettings(ctx context.Context, isEnabled bool, periodSeconds int64) error
	ListServices(ctx context.Context) (*velez_api.ListAutoUpdateServices_Response, error)
	SetService(
		ctx context.Context, req *velez_api.SetServiceAutoUpdate_Request,
	) (*velez_api.SetServiceAutoUpdate_Response, error)
}

// TransferInService - the target side of a container transfer: issues transfer
// tokens and receives the Transfer stream.
type TransferInService interface {
	CreateToken(ctx context.Context) (token string, expiresAt time.Time, err error)
	Receive(ctx context.Context, stream velez_api.TransferAPI_TransferServer) error
}

// TransferOutService - the source side of a container transfer.
type TransferOutService interface {
	Plan(ctx context.Context, containerName string) (domain.TransferPlan, error)
	Start(ctx context.Context, req domain.StartTransferReq) (uuid.UUID, error)
	Cancel(ctx context.Context, id uuid.UUID) error
	List(ctx context.Context) ([]domain.Transfer, error)
	// FailInterrupted is the startup sweep: transfers left PENDING/RUNNING by a
	// previous process can never finish and are marked FAILED.
	FailInterrupted(ctx context.Context) error
}

//nolint:interfacebloat
type DindService interface {
	IssueDindCertificate(ctx context.Context, req *velez_api.IssueDindCertificate_Request) error
	UpdateDindPorts(ctx context.Context, req *velez_api.UpdateDindPorts_Request) error
	SetDindSocketExposure(ctx context.Context, req *velez_api.SetDindSocketExposure_Request) error
	CheckDindPorts(ctx context.Context, req *velez_api.CheckDindPorts_Request) (*velez_api.CheckDindPorts_Response, error)
	ListDindContainers(ctx context.Context, name, environment string) ([]*velez_api.DindContainer, error)
	GetDindCertificate(ctx context.Context, name, environment string) (domain.DindCertificateView, error)
	GetDindClientBundle(ctx context.Context, name, environment string) (domain.DindClientBundle, error)
	CreateDind(ctx context.Context, req domain.CreateDindReq) error
	ListDinds(ctx context.Context) ([]domain.DindView, error)
	DropDind(ctx context.Context, name string) error
}

// S3Service - Garage-backed S3 instances, their buckets and keys.
//
//nolint:interfacebloat
type S3Service interface {
	// CreateInstance enqueues the create_s3_instance task; the caller watches
	// it by the instance name.
	CreateInstance(ctx context.Context, req *velez_api.CreateS3Instance_Request) error
	ListInstances(ctx context.Context, paging domain.Paging) ([]domain.S3Instance, uint64, error)
	DropInstance(ctx context.Context, name string) error
	GetInstanceCredentials(ctx context.Context, name string) (domain.S3InstanceCredentials, error)
	ListBuckets(ctx context.Context, instanceName string) ([]domain.S3Bucket, error)
	CreateBucket(ctx context.Context, instanceName, bucketName, ownerService string) (domain.S3Bucket, error)
	DeleteBucket(ctx context.Context, instanceName, bucketName string) error
	SetBucketAccess(ctx context.Context, instanceName string, access domain.S3BucketAccess) (domain.S3Bucket, error)
	ListKeys(ctx context.Context, instanceName string) ([]domain.S3Key, error)
	CreateKey(
		ctx context.Context, instanceName, keyName string, access []domain.S3BucketAccess,
	) (domain.S3KeyCredentials, error)
	DeleteKey(ctx context.Context, instanceName, accessKeyId string) error
	GetKeyCredentials(ctx context.Context, instanceName, accessKeyId string) (domain.S3KeyCredentials, error)
}

// CouchdbService - CouchDB-as-a-Service instances and their databases.
// ClickhouseService - ClickHouse-as-a-Service instances, topology and databases.
type ClickhouseService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateClickhouseInstance_Request,
	) (*velez_api.CreateClickhouseInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListClickhouseInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropClickhouseInstance_Response, error)
	GetInstanceCredentials(ctx context.Context, name string) (*velez_api.GetClickhouseInstanceCredentials_Response, error)
	AddNode(ctx context.Context, req *velez_api.AddClickhouseNode_Request) (*velez_api.AddClickhouseNode_Response, error)
	GetTopology(ctx context.Context, name string) (*velez_api.GetClickhouseTopology_Response, error)
	ListDatabases(ctx context.Context, instanceName string) (*velez_api.ListClickhouseDatabases_Response, error)
	CreateDatabase(
		ctx context.Context, req *velez_api.CreateClickhouseDatabase_Request,
	) (*velez_api.CreateClickhouseDatabase_Response, error)
	DeleteDatabase(
		ctx context.Context, req *velez_api.DeleteClickhouseDatabase_Request,
	) (*velez_api.DeleteClickhouseDatabase_Response, error)
}

type CouchdbService interface {
	CreateInstance(
		ctx context.Context, req *velez_api.CreateCouchdbInstance_Request,
	) (*velez_api.CreateCouchdbInstance_Response, error)
	ListInstances(ctx context.Context) (*velez_api.ListCouchdbInstances_Response, error)
	DropInstance(ctx context.Context, name string) (*velez_api.DropCouchdbInstance_Response, error)
	GetInstanceCredentials(ctx context.Context, name string) (*velez_api.GetCouchdbInstanceCredentials_Response, error)
	ListDatabases(ctx context.Context, instanceName string) (*velez_api.ListCouchdbDatabases_Response, error)
	CreateDatabase(
		ctx context.Context, req *velez_api.CreateCouchdbDatabase_Request,
	) (*velez_api.CreateCouchdbDatabase_Response, error)
	DeleteDatabase(
		ctx context.Context, req *velez_api.DeleteCouchdbDatabase_Request,
	) (*velez_api.DeleteCouchdbDatabase_Response, error)
	SetupCouchdbReplication(
		ctx context.Context, req *velez_api.SetupCouchdbReplication_Request,
	) (*velez_api.SetupCouchdbReplication_Response, error)
	GetCouchdbReplicationStatus(
		ctx context.Context, req *velez_api.GetCouchdbReplicationStatus_Request,
	) (*velez_api.GetCouchdbReplicationStatus_Response, error)
	DeleteCouchdbReplication(
		ctx context.Context, req *velez_api.DeleteCouchdbReplication_Request,
	) (*velez_api.DeleteCouchdbReplication_Response, error)
}

//nolint:interfacebloat // instance lifecycle + backend validation seams of HAProxy service
type HaproxyService interface {
	BootstrapVcnSidecar(
		ctx context.Context, req *velez_api.BootstrapVcnSidecar_Request,
	) (*velez_api.BootstrapVcnSidecar_Response, error)
	ValidatePgBackend(ctx context.Context, req *velez_api.ValidatePgBackend_Request) error
	ValidateCouchdbBackend(ctx context.Context, req *velez_api.ValidateCouchdbBackend_Request) error
	CreateInstance(ctx context.Context, req *velez_api.CreateHaproxyInstance_Request) error
	ValidateTarget(ctx context.Context, req *velez_api.ValidateHaproxyTarget_Request) (string, error)
	ListInstances(ctx context.Context, paging domain.Paging) ([]domain.HaproxyInstance, uint64, error)
	DropInstance(ctx context.Context, name string) error
	SelectMaster(ctx context.Context, req *velez_api.SelectHaproxyMaster_Request) error
	ResolveMasterSelection(
		ctx context.Context, name string,
	) (instance domain.HaproxyInstance, containerId string, err error)
}

//nolint:interfacebloat // instance lifecycle + config editing seams of one WebServer service
type WebServerService interface {
	EnableAcmeDnsCerts(ctx context.Context, req *velez_api.EnableAcmeDnsCerts_Request) (string, string, error)
	EnableAcmeCerts(ctx context.Context, req *velez_api.EnableAcmeCerts_Request) (string, error)
	DisableAcmeCerts(ctx context.Context, req *velez_api.DisableAcmeCerts_Request) error
	GetOnboardPreview(
		ctx context.Context, req *velez_api.GetOnboardPreview_Request,
	) (*velez_api.GetOnboardPreview_Response, error)
	OnboardInstance(
		ctx context.Context, req *velez_api.OnboardWebServer_Request,
	) (*velez_api.OnboardWebServer_Response, error)
	ApplyOnboarding(ctx context.Context, name string) error
	CreateInstance(ctx context.Context, req *velez_api.CreateWebServer_Request) error
	ListInstances(ctx context.Context, paging domain.Paging) ([]domain.WebServer, uint64, error)
	GetInstance(ctx context.Context, name string) (domain.WebServer, error)
	ReloadInstance(ctx context.Context, name string) (validatorOutput string, err error)
	DropInstance(ctx context.Context, name string) (bool, error)
	ListConfigs(ctx context.Context, name string) ([]domain.WebServerConfigEntry, error)
	GetConfig(ctx context.Context, name, fileName string) (string, error)
	PutConfig(
		ctx context.Context, name, fileName, content string, saveMode velez_api.WebServerConfigSaveMode,
	) (validatorOutput string, err error)
	CreateSite(ctx context.Context, name, fileName, content string) error
	SetSiteEnabled(ctx context.Context, name, fileName string, isEnabled bool) error
}

// ServiceConfigResolver - one config per service. Writes go to matreshka
// when it is enabled, else straight onto the CreateSmerd request; reads come
// from matreshka, else from the running container.
type ServiceConfigResolver interface {
	WriteEnv(ctx context.Context, request *velez_api.CreateSmerd_Request, env map[string]string) error
	WriteFile(ctx context.Context, request *velez_api.CreateSmerd_Request, path string, content []byte) error
	ReadEnv(ctx context.Context, serviceName, environment string) (map[string]string, error)
	ReadFile(ctx context.Context, serviceName, environment, path string) ([]byte, error)
	Delete(ctx context.Context, serviceName string) error
}

// AddressBook discovers where a service's resources can be reached and serves it from the address registry.
type AddressBook interface {
	// Addresses returns the registered addresses of one service for an address name (e.g. domain.WebUiAddressName).
	Addresses(ctx context.Context, serviceName, addressName string) ([]domain.ServiceAddress, error)
	// Rebuild re-crawls every environment's Docker and the VCN into the registry.
	Rebuild(ctx context.Context) error
	// RebuildAsync marks a rebuild as running and runs it in the background. Like Rebuild, it fails with
	// user_errors.ErrAddressesRebuildInProgress while another rebuild is running.
	RebuildAsync(ctx context.Context) error
	// RebuildStatus is a cheap snapshot of the current or last rebuild.
	RebuildStatus() domain.AddressRebuildStatus
	// Sync re-crawls one service and replaces its registered DOCKER and VCN addresses,
	// removing a scope that no longer has any.
	Sync(ctx context.Context, serviceName string) error
	// Drop removes a service's DOCKER and VCN addresses (never its legacy interservice addrs).
	Drop(ctx context.Context, serviceName string) error
}
