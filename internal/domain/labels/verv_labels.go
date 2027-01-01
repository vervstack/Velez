package labels

import (
	"github.com/docker/docker/api/types/image"
)

const (
	DindSocketExposedLabel  = "velez.dind.socket_exposed"
	DindSocketHostPortLabel = "velez.dind.socket_host_port"
	DindPortRangesLabel     = "velez.dind.port_ranges"

	// CreatedWithVelezLabel - helps Velez identify it's owns containers.
	// Set by default when using docker.Docker.
	CreatedWithVelezLabel = "CREATED_WITH_VELEZ"
	Sidecar               = "SIDECAR"
	VervServiceLabel      = "VERV_SERVICE"
	MatreshkaConfigLabel  = "MATRESHKA_CONFIG_ENABLED"
	AutoUpgrade           = "VELEZ_AUTO_UPGRADE"
	// AutoUpgradeBumpLevel values: major | minor | patch; absent means patch.
	AutoUpgradeBumpLevel = "VELEZ_AUTO_UPGRADE_BUMP_LEVEL"
	// DependsOnLabel — comma-separated list of service names this service depends on.
	// Used by GetServiceGraph to discover and persist service-to-service dependencies.
	DependsOnLabel = "VERV_DEPENDS_ON"
	// SuffixLabel stores the ContainerSuffix value this Velez instance was configured with.
	// Used to isolate containers when multiple Velez instances share the same Docker host.
	SuffixLabel = "VELEZ_SUFFIX"

	// Service metadata labels — stored on Docker containers, surfaced via AboutService.
	DescriptionLabel = "velez.description"
	ServiceTypeLabel = "velez.type"
	TeamLabel        = "velez.team"
	RepoLabel        = "velez.repo"
	PortLabel        = "velez.port"
	EnvLabel         = "env"

	// OnboardedFromLabel is stamped on a container created by register_container's recreate; its value is the id of
	// the container it replaced. While that container still exists it waits for FinishOnboarding.
	OnboardedFromLabel = "velez.onboarded_from"

	// ElevatedAccessLabel set to ElevatedAccessAllowedValue marks a container whose owner explicitly allowed
	// elevated access (privileged, caps, devices, host namespaces, docker socket) for its image, regardless of the
	// image whitelist. Server-internal only: public requests may not carry it.
	ElevatedAccessLabel        = "velez.elevated_access"
	ElevatedAccessAllowedValue = "allowed"

	// DisplayNameLabel carries the human-facing service name, distinct from
	// VervServiceLabel when the latter carries a storage-layer prefix (see
	// PgaasNamePrefix et al. below) - e.g. a runner instance named
	// "gitlab_runner_Artel" displays as "Artel". Written alongside
	// VervServiceLabel wherever a prefix is applied. Absent on containers
	// created before this label existed - callers fall back to the
	// (possibly prefixed) name.
	DisplayNameLabel = "velez.display_name"

	// PgaasInstanceLabel marks a container as a Postgres-as-a-Service instance
	// provisioned by pgaas.CreatePgInstance. In single-node/dev mode (no
	// velez.pg_instances / velez.secrets tables) the local_storage backend
	// treats the labelled container as the system of record for the
	// instance's db name, user, port and generated password - see
	// internal/storage/local_storage/pg_instances.go and secrets.go. Always
	// paired with VervServiceLabel set to the instance name.
	PgaasInstanceLabel = "velez.pgaas"

	// RunnerInstanceLabel marks a container as a Runners-as-a-Service instance
	// provisioned by runneraas.CreateRunner. RunnerProviderLabel/
	// RunnerScopeLabel/RunnerTargetLabel/RunnerLabelsLabel carry the runner's
	// facts directly as container labels rather than provider-specific env
	// vars - the single-node/dev local_storage backend reads them straight off
	// the container (see internal/storage/local_storage/runners.go), which is
	// what keeps that backend provider-agnostic instead of having to parse
	// each Provider's own env var vocabulary. Always paired with
	// VervServiceLabel set to the instance name. Always inert in cluster mode,
	// where velez.runners is authoritative.
	RunnerInstanceLabel = "velez.runner"
	RunnerProviderLabel = "velez.runner.provider"
	RunnerScopeLabel    = "velez.runner.scope"
	RunnerTargetLabel   = "velez.runner.target"
	RunnerLabelsLabel   = "velez.runner.labels"
	// RunnerBaseUrlLabel carries a runner's git provider base URL (e.g. a
	// self-managed GitLab instance's URL). Empty for a provider with a
	// single fixed API host (GitHub).
	RunnerBaseUrlLabel = "velez.runner.base_url"
	// RunnerDindLabel carries the name of the DinD service a runner talks to.
	// Absent when the runner uses a docker_socket_address or the host socket.
	RunnerDindLabel = "velez.runner.dind"
	// RunnerGitlabIdLabel carries the GitLab runner id minted at create.
	RunnerGitlabIdLabel = "velez.runner.gitlab_id"

	// RegistryaasInstanceLabel marks a container as a
	// Container-Registry-as-a-Service instance provisioned by
	// registryaas.CreateRegistryInstance. Credentials live in an htpasswd
	// file inside the registry-auth volume, not container env vars, so -
	// unlike PgaasInstanceLabel - username, port and ui_port are carried
	// directly as labels for the single-node/dev local_storage backend to
	// read back (see internal/storage/local_storage/registry_instances.go),
	// the same label-derived approach RunnerInstanceLabel uses. Always
	// paired with VervServiceLabel set to the instance name. Always inert in
	// cluster mode, where velez.registry_instances is authoritative.
	RegistryaasInstanceLabel = "velez.registryaas"
	RegistryaasUsernameLabel = "velez.registryaas.username"
	RegistryaasPortLabel     = "velez.registryaas.port"
	RegistryaasUiPortLabel   = "velez.registryaas.ui_port"

	// DindInstanceLabel marks a container as a Docker-in-Docker service
	// provisioned by dinds.CreateDind. DindSysboxLabel carries whether the
	// daemon runs in the Sysbox runtime. Always paired with VervServiceLabel
	// set to the instance name. Always inert in cluster mode, where
	// velez.dind_instances is authoritative.
	DindInstanceLabel = "velez.dind"
	DindSysboxLabel   = "velez.dind.is_sysbox_enabled"

	// S3InstanceLabel marks the Garage container of an S3 instance (value:
	// the instance name); S3WebUiLabel marks its garage-webui sidecar (value:
	// the instance name). Velez keeps no per-instance table - the labels and
	// the container's port bindings are the source of truth.
	S3InstanceLabel = "velez.s3"
	S3WebUiLabel    = "velez.s3.web_ui"

	// CouchdbInstanceLabel marks a container as a CouchDB-as-a-Service instance
	// (value: the instance name).
	CouchdbInstanceLabel = "velez.couchdb"

	// RedisInstanceLabel marks a Redis AAS container (value: instance service name).
	// Group, role and master labels carry topology state (S3-style label-derived).
	RedisInstanceLabel = "velez.redis"
	RedisGroupLabel    = "velez.redis.group"
	RedisRoleLabel     = "velez.redis.role"
	RedisMasterLabel   = "velez.redis.master"
	// RedisSentinelLabel marks a Redis Sentinel companion sidecar (value: group name).
	RedisSentinelLabel    = "velez.redis.sentinel"
	RedisSentinelForLabel = "velez.redis.sentinel-for"

	// ClickhouseInstanceLabel marks a ClickHouse AAS container (value: instance
	// service name). Keeper/cluster topology is derived from labels + rendered config.
	ClickhouseInstanceLabel      = "velez.clickhouse"
	ClickhouseGroupLabel         = "velez.clickhouse.group"
	ClickhouseShardLabel         = "velez.clickhouse.shard"
	ClickhouseReplicaLabel       = "velez.clickhouse.replica"
	ClickhouseKeeperIdLabel      = "velez.clickhouse.keeper-id"
	ClickhouseReachableHostLabel = "velez.clickhouse.reachable-host"

	// KafkaInstanceLabel marks a Kafka AAS broker container (value: instance
	// service name). Cluster/node identity is label-derived.
	KafkaInstanceLabel          = "velez.kafka"
	KafkaGroupLabel             = "velez.kafka.group"
	KafkaClusterIdLabel         = "velez.kafka.cluster-id"
	KafkaNodeIdLabel            = "velez.kafka.node-id"
	KafkaRoleLabel              = "velez.kafka.role"
	KafkaControllerExposedLabel = "velez.kafka.controller-exposed-port"

	// HaproxyInstanceLabel marks an HAProxy container with its instance name.
	// The label and the mounted HAProxy config are the source of truth. There
	// is no separate instance table.
	HaproxyInstanceLabel        = "velez.haproxy"
	HaproxySidecarLabel         = "velez.haproxy-vcn"
	HaproxyNetworkOwnerLabel    = "velez.haproxy-vcn-owner"
	HaproxyNetworkIdsLabel      = "velez.haproxy-network-ids"
	HaproxyPortReservationLabel = "velez.haproxy-port-reservation"
	HaproxyEngineLabel          = "velez.haproxy-engine"

	// WebServerInstanceLabel marks the nginx container and retained config volume.
	WebServerInstanceLabel   = "velez.webserver"
	WebServerOriginalIdLabel = "velez.webserver.original_id"

	WebUiForLabel  = "velez.web_ui_for"
	WebUiPortLabel = "velez.web_ui_port"

	// PgaasNamePrefix, RegistryaasNamePrefix, S3NamePrefix,
	// GitlabRunnerNamePrefix and GithubRunnerNamePrefix are prepended to the
	// instance name at the point each service type first derives it from the request - see
	// pgaas.buildPgDescriptor, create_registry_instance.go's BuildJobs and
	// create_runner.go's BuildJobs. Applying the prefix there, rather than at
	// the shared create_smerd container-create chokepoint, keeps the
	// container name the same string used everywhere else to look the
	// instance back up (volume name, hostname, VervServiceLabel, DB/list join
	// key).
	PgaasNamePrefix        = "pgaas_"
	RegistryaasNamePrefix  = "cr_"
	HaproxyNamePrefix      = "haproxy_"
	S3NamePrefix           = "s3_"
	CouchdbNamePrefix      = "couchdb_"
	RedisNamePrefix        = "redis_"
	ClickhouseNamePrefix   = "clickhouse_"
	KafkaNamePrefix        = "kafka_"
	GitlabRunnerNamePrefix = "gitlab_runner_"
	GithubRunnerNamePrefix = "github_runner_"

	// NetworkManagedLabel marks a Docker network as created and managed by Velez
	// (value: NetworkManagedLabelValue). Networks stamped with it are scoped to an
	// environment via SuffixLabel; unlabelled networks are foreign.
	NetworkManagedLabel      = "velez.network"
	NetworkManagedLabelValue = "true"

	// TagLabelPrefix - per docs/features/vervonomicon.md's "Mapping onto
	// CreateSmerd.Request" table, each vervonomicon service.tags entry
	// becomes a label "verv.tag.<tag>", mirroring the dotted velez.*
	// metadata labels above rather than the older SCREAMING_SNAKE ones.
	TagLabelPrefix = "verv.tag."

	// TagLabelValue is the value written for every verv.tag.<tag> label -
	// the tag's presence is the signal, matching the boolean-label
	// convention container_manager already uses ("true").
	TagLabelValue = "true"

	// SwapperLabel marks the throwaway velez-swapper container Velez creates
	// to redeploy itself; the value is the id of the target Velez container.
	SwapperLabel = "velez.swapper"
	// RollbackLabel marks the old Velez container renamed to velez-rollback
	// while the rollback window is still open.
	RollbackLabel = "velez.rollback"
)

func IsMatreshkaImage(r *image.InspectResponse) bool {
	if r == nil || r.Config == nil || len(r.Config.Labels) == 0 {
		return false
	}

	return r.Config.Labels[MatreshkaConfigLabel] == "true"
}
