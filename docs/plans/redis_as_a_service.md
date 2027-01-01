# Redis-as-a-Service — feature plan

Status: approved (2027-01-01). Product rules: `docs/product-rules/redis.md`.
Shared contract: `docs/product-rules/as-a-service.md`.

Trello card: `6b3759b5b60a390474b23106` (Verv board, InProgress).

## Locked user decisions

- Default create makes **one standalone Redis master** (`redis_<bare>`).
- Multi-node is opt-in after creation via **Add node**: a new Velez Redis node
  attached as a replica (`replicaof`) to a reachable master — on this machine
  or any other machine/endpoint ("group from anywhere") — plus Sentinel
  companions for automatic failover once >=2 nodes exist.
- Redis typed sub-resource CRUD is explicitly cut (approved §2.4 cut).

## Already landed in shared Phase 1 (do not re-edit unless needed)

- `api/grpc/redis_api.proto` (`RedisAPI` with Create/List/Drop/GetCredentials/
  AddRedisNode/GetRedisTopology) and `tasks.proto` payloads
  (`CreateRedisInstanceTaskPayload`, `DropRedisInstanceTaskPayload`,
  `AddRedisNodeTaskPayload`). Regenerate with `moti g` (pinned tools already match).
- Labels in `internal/domain/labels/verv_labels.go`: `RedisInstanceLabel`,
  `RedisGroupLabel`, `RedisRoleLabel`, `RedisMasterLabel`, `RedisSentinelLabel`,
  `RedisNamePrefix`. `LabelServiceRedis` in `service_labels.go`, `classifySmerdLabels`.
- `SERVICE_PATTERN_REDIS` enum, `RedisPattern` in `RegisterContainer` oneof
  (field 20), `RegisterContainerTaskPayload` fields 43–44 (`redis_instance_name`,
  `redis_pending_secret_owner`), `registerPatternDescriptors` + runner_defaults.
- Builtin descriptor `builtin/redis/` (`redis:7.4`, port `6379`, volume `/data`,
  `command` shell runs `redis-server --appendonly yes --requirepass "$REDIS_PASSWORD"
  --masterauth "$REDIS_PASSWORD"`). Included in `builtin.go` `go:embed`.

## Storage & secrets (S3 label-derived model — NO satellite table)

- Do **not** change `storage.Storage` or add SQL migrations for instances.
- Instance facts come from containers selected by exact `VERV_SERVICE` label +
  non-empty `RedisInstanceLabel` (never Docker `name` substring filter), joined
  with `VervServicesService.List` for environment/status (mirror
  `s3aas/discovery.go` + `s3aas/instances.go` `serviceBaseByName`).
- Password: `secrets.Store` only. SecretRef scope `"redis"`, key `"admin_password"`,
  owner = bare instance name (define helpers in `internal/domain/redis.go`, e.g.
  `RedisAdminPasswordSecretRef(owner string)`). Use existing `ensureSecret`
  (`internal/jobs/create_s3_instance.go:229`). Password also in container env
  `REDIS_PASSWORD` (create overlay), which survives on container inspect.
  After a Velez restart `secrets.Store` recovers from `velez.secrets` (cluster)
  or its mounted-volume file (`local_storage/secrets.go` non-special scopes —
  `docs/product-rules/secrets.md` explicitly allows this). Never `NewStatic`.
- Topology metadata labels on Redis root containers:
  - `velez.redis.group`: bare group name (defaults to initial master's bare name).
  - `velez.redis.role`: `"master"` or `"replica"`.
  - `velez.redis.master`: reachable `host:port` of master (for replicas) or empty
    for master. All set at container create so restart/redeploy reads them back.

## Backend implementation

### Descriptor → `CreateNewDeploy` (mirror `create_couchdb_instance.go` / `create_s3_instance.go`)

- `builtin.Read("redis")` → `vervonomicon.MergeEnvironment` → `SourceKindBuiltin`
  → box via `NewBoxResolver(boxes).ResolveRequest` → unique volume name
  (`<fullName>-data` so volumes never collide between nodes) → port overlay:
  container `6379` with host port from `port_reservation_id` / resolved host port
  when published (persist `ExposedPort` in payload so retries reuse it); when
  unpublished set `Ports = nil` (or leave internal) and
  `vervonomicon.BindEnvironmentNetwork(req)`.
- Env overlay via `configResolver.WriteEnv` / `setRequestEnv`: `REDIS_PASSWORD`
  from `secrets.Store`. Labels: `VERV_SERVICE = redis_<bare>`,
  `DisplayNameLabel = <bare>`, `RedisInstanceLabel = redis_<bare>` (non-empty!),
  group/role/master labels. Owner binding `ServiceResources().UpsertResource`
  with resource type `"redis"`.
- Use `recordDeployBaseline` BEFORE `VervServicesService.CreateNewDeploy` and
  `waitForSmerdDeployAfter` after (see CouchDB/S3 create jobs). After smerd is
  running, poll `redis-cli -a "$REDIS_PASSWORD" --no-auth-warning ping` via
  `runtime.Exec` until `PONG` (healthcheck alone is not enough for API asserts).

### Create job (`internal/jobs/create_redis_instance.go`, Action `create_redis_instance`)

Steps: `ensure_redis_secret` → `resolve_redis_ports` (port manager
`deployPortHolds` + `newPortReservation`, `PortReservationId` persisted) →
`deploy_redis` (`CreateNewDeploy`) → `wait_redis_deploy` (smerd wait + live
`PONG` check) → `bind_redis_owner` (optional) + address sync (`syncAddressesJob`).
Registered in `internal/app/custom.go` `jobs.NewRegistry()` before `SetRegistry`.

### AddRedisNode job (`internal/jobs/add_redis_node.go`, Action `add_redis_node`)

Input validated by service: `target_name` (existing Velez Redis instance, bare or
`redis_` prefixed — normalize by copying, never mutate caller pointers) or
`source_master_endpoint` (`host:port`) + optional `source_password`. New bare
`name` must pass `domain.ValidateInstanceName` and not collide with existing
`redis_<bare>` service.

Determine master credentials: master password from source target's
`secrets.Store` ref (or container env `REDIS_PASSWORD`), or `source_password`
passed by transport via pending `secrets.Store` ref (transport writes pending
ref before enqueue; job moves/copies to new node's `secrets.Store` ref via
`ensureSecret`/copy step and deletes pending ref on success; never put raw
password into task payload).

Resolve new node's reachable Redis endpoint for master link and announce:
- If `source_master_endpoint` given: parse `host:port`. Else derive master
  reachable endpoint from target container: for same-host links (new node will
  be attached to same environment network) use target's internal network
  endpoint (`redis_<bare>:6379` or container IP on environment network — verify
  reachability from new container via `redis-cli -h <host> -p <port> ... ping`
  exec after new container starts; if fails and target has published port, retry
  with target published `host:port`). Prefer explicit user override always.
- New replica overlay command/env (override descriptor command cleanly):
  run `redis-server --appendonly yes --requirepass "$REDIS_PASSWORD"
  --masterauth "$REDIS_PASSWORD" --replicaof <masterHost> <masterPort>`
  (+ `--replica-announce-ip <replica_announce_host> --replica-announce-port
  <replica_announce_port>` when `replica_announce_host` set; else for cross-host
  published links set announce to published host/port via explicit fields).
  Keep password in `REDIS_PASSWORD` env expanded by `sh -c` (same as descriptor).
- Labels on new replica: group = source group (or source bare name), role =
  `"replica"`, master = `<masterHost>:<masterPort>`.
- Steps: ensure secret → resolve ports (publish new replica `6379` when
  `is_port_published` or cross-machine announce requires host port — if
  `replica_announce_port` explicitly given use it, else allocate host port and
  publish container 6379 so peers/Sentinels can reach it) → deploy new replica →
  wait smerd + verify replication via `INFO replication` exec (`role:slave`,
  `master_link_status:up`) → **ensure Sentinel companions on all group nodes**
  → sync addresses.

### Sentinel companions (S3 WebUI sidecar pattern — `internal/jobs/create_s3_web_ui.go`)

- When group node count >=2, ensure one Sentinel container per group Redis node
  (idempotent: find existing by `VERV_SERVICE = <rootService>` AND non-empty
  `labels.RedisSentinelLabel` or `labels.Sidecar` + `RedisSentinelLabel`).
- Sidecar spec: image `redis:7.4`, `HostConfig.NetworkMode =
  container.NetworkMode("container:" + rootContainerID)`, labels:
  `VERV_SERVICE = rootService`, `labels.Sidecar = "true"`,
  `RedisSentinelLabel = group`, `DisplayNameLabel` etc. `PortBindings` on
  sidecar empty; **root publishes Sentinel port 26379** (host port allocated via
  port manager and published on root — for roots created before Sentinel existed,
  root's port bindings need host port added via `VervServicesService` deploy /
  recreate OR simpler: Sentinel listens on `26379` on shared netns and
  `sentinel announce-port` uses reachable port; for local Docker sidecars on
  same user-defined bridge network other Sentinels/clients can also reach
  `<rootContainerIP>:26379` without host publishing — implement host port
  publishing on root via container port recreation ONLY if not already reachable,
  and always record `sentinel_exposed_port` in labels when published).
- Run sidecar via `sh -c` writing `/tmp/sentinel.conf` from env (`SENTINEL_QUORUM`,
  `MASTER_ADDR`, `MASTER_PORT`, `ANNOUNCE_IP`, `ANNOUNCE_PORT`, `SENTINEL_PASSWORD`,
  `MASTER_PASSWORD`) then `exec redis-sentinel /tmp/sentinel.conf`:
  - `port 0.0.0.0`? Bind `0.0.0.0` (`bind 0.0.0.0`, `protected-mode no` so external
    clients/Sentinels can connect — password guard `requirepass` and `masterauth`
    on Sentinel: set Sentinel `requirepass` = Redis admin password and
    `masterauth` = Redis admin password so Sentinels authenticate to Redis and
    optionally each other `sentinel auth-pass`? If `requirepass` on Sentinel then
    `SENTINEL get-master-addr-by-name` needs `-a password` — fine, Velez has it.
    Keep `protected-mode no` + `bind 0.0.0.0`, `requirepass` = group password,
    `masterauth` = group password for Redis auth).
  - `sentinel monitor velez-master <masterAddr> <masterPort> <quorum>` (quorum =
    majority of group nodes, minimum 1; for 2 nodes = 2 — UI shows note that 3
    nodes tolerate 1 node failure).
  - `sentinel down-after-milliseconds velez-master 5000`,
    `sentinel failover-timeout velez-master 30000`, `sentinel parallel-syncs velez-master 1`,
    `sentinel resolve-hostnames yes` + `sentinel announce-hostnames yes`.
  - `sentinel announce-ip <announceIP>` and `sentinel announce-port <port>` when
    peer reachability needs explicit announce (use root published host IP or
    internal container IP on shared Docker network).
  - Peers discovery: after all Sentinels up, run `SENTINEL meet <peerHost> <peerPort>`
    from each Sentinel to others (via `redis-cli -h 127.0.0.1 -p 26379 -a <pw>
    --no-auth-warning SENTINEL meet ...` exec on each root) so Sentinels form one
    cluster without config file pre-listing peers. Idempotent (Sentinel dedupes).
- Reuse runtime `ContainerCreate` + start/`Restart` pattern from
  `deployGarageWebUiJob` with `Rollback` cleanup. Containers carry `Sidecar` and
  `VERV_SERVICE` labels so `VervServicesService.Remove(DropRunningInstances:
  true)` and `discoverSidecars`/`recreateSidecarsJob` handle them (verify
  `recreateSidecarsJob` copies env/cmd — since Sentinel config is generated from
  inline `sh -c` env vars in `Cmd`, cloned `Cmd`+`Env` recreates identical config).

### Live credentials, topology, drop

- `GetRedisInstanceCredentials` (service `internal/service/service_manager/redisaas/`):
  - Read password from `secrets.Store` (fallback container env `REDIS_PASSWORD`
    if missing ref on legacy/onboarded container — persist back via `Put`).
  - Internal endpoint: `<serviceName>:6379` (environment network) and/or container
    address; external endpoint: published host:port (`localhost:<exposedPort>` or
    container host IP); VPN endpoint if VCN sidecar address available.
  - `current_master_endpoint`: if group has Sentinels, query one reachable
    Sentinel via exec `redis-cli -h 127.0.0.1 -p 26379 -a <pw> --no-auth-warning
    SENTINEL get-master-addr-by-name velez-master` (fallback TCP if needed) and
    parse ip/port (if Sentinel returns `127.0.0.1` from another machine's
    viewpoint map to node's reachable endpoint). Else standalone/master endpoint.
  - `replica_endpoints` and `sentinel_endpoints` lists from group containers.
- `GetRedisTopology`: group containers by `RedisGroupLabel` (and also include
  target itself if no group label — group defaults to its own bare name); return
  role, endpoint, status, current master endpoint (Sentinel query if present).
- Drop (`drop_redis_instance.go`, Action `drop_redis_instance`): mirror
  `drop_couchdb_instance.go` — `VervServicesService.Remove` with
  `DropRunningInstances: true` (removes root + Sentinel sidecars with
  `VERV_SERVICE`), best-effort volume removal (`<service>-data` and labels/volume
  suffix match, `ts-sidecar` volume per §6), delete `secrets.Store` ref, config
  `Delete`, service dependencies/address book cleanup. Dropping a replica does
  NOT touch master data.

## Engine client

- Small package `internal/clients/redis` (or service-local helpers) using
  `container_runtime.ContainerRuntime.Exec` to run `redis-cli --no-auth-warning
  -a <pw> ...` (pass password via env `REDISCLI_AUTH` in `container.ExecOptions.Env`
  so password is not in command args/logs!). Return output / non-zero exit as
  `user_errors.New(...)`.

## Transport & wiring

- `internal/transport/redis_api_impl/` mirroring `couchdb_api_impl/`:
  `Impl` embedding `UnimplementedRedisAPIServer`, `New(services service.Services)`,
  `Register`, `Gateway` returning `("/api/redis/", mux)`. `Create`/`Drop`/`AddNode`
  enqueue via service and return `{entity_id, action}`; `List` merges
  `provisioning` (`common.ProvisioningTasksToPb` pattern).
- Service interface `RedisService` in `internal/service/service.go` and method
  `Redis() RedisService` on `Services`; field + init in
  `internal/service/service_manager/services.go` (use `jobs.<Engine>Action` consts,
  avoid duplicate string consts); registration in `internal/app/custom.go`
  (`Init` jobs registry + `InitApiServer` `c.serverManager.AddImplementation`).
- Enqueue with `jobsEngine.EnqueueReplacing(ctx, serviceName, action, payload)`
  and return entity_id/action that `TasksApi.WatchTask` can watch (match existing
  CouchDB pattern for `entity_id` — verify whether `WatchTask` uses `name` or
  `entity_id` and match CouchDB's exact working convention).

## Onboarding backend (typed `redis`)

- `container_register.go` dispatch `req.GetRedis() != nil` → `registerRedis`
  (model on `container_register_couchdb.go`), `validateRegisterPatterns` allow,
  `previewPattern` → `SERVICE_PATTERN_REDIS`, `RegisteredPatternLabels` stamp
  `RedisInstanceLabel` (non-empty `serviceName`) + `VervServiceLabel` +
  `DisplayNameLabel` + `RedisRoleLabel = "master"`.
- Verify candidate Redis password before recreate via `ExecInspectedContainer`
  or runtime exec inside candidate container (`redis-cli -h <containerIP>
  -a <pw> ping` — note loopback vs interface IP, prefer container IP or exec
  `redis-cli` inside container with candidate auth; handle no-auth container if
  password empty only when Redis has no requirepass — then generate password and
  apply on recreate via `REDIS_PASSWORD` ExtraEnv + descriptor command, or keep
  user-supplied). Store pending secret in `secrets.Store` scope
  `"redis-onboarding-pending"` (`redis_pending_secret_owner` field 44), move to
  final `"redis"` scope after registration succeeds.
- Add `req.GetRedis() != nil` to role-change rejection in
  `container_register_roles.go` `validateRecreateFreeRequest` (role changes stay
  generic-only). `register_container.go` BuildJobs chain: include credential
  verify, bind mount/port link handling, upsert final secret ref, and recreate
  env fill (`REDIS_PASSWORD` + requirepass command so onboarded Redis keeps auth
  on recreate — note generic pattern recreation clones Cmd; if candidate Redis
  had no `--requirepass` in Cmd, set Cmd or config on recreate consistently and
  record `RedisRoleLabel`).

## Frontend (Phase 4)

- List page `/redis` (`pages/redis/RedisPage.tsx` + `redisaas.ts` API class +
  `queries/redis.ts`), `InstanceCount`, `ProvisioningRow`, `isInstanceProvisioning`,
  rounded table with bare `display_name`, role/group summary, port, environment,
  created date, link to `/service/:key`, `AvailableOnboardings serviceType="redis"`
  (`AvailableOnboardings.tsx` `Props.serviceType` union widened; default
  `/services` filter keeps showing `redis`).
- `CreateServiceDialog`: product card `Redis` (`serviceScreen.ts`, hero icon in
  `serviceHeroIcons.tsx` + `components/base/icons/RedisIcon.tsx` — satisfies
  `serviceHeroIcons.test.ts` including `PRODUCT_SCREEN_HERO_ICONS` and
  `SERVICE_LABEL_HERO_ICONS`), `RedisScreen` with Name, Environment, BoxSelector,
  PortExposure, optional Owner service, `TaskProgressScreen`. Default create
  always 1 standalone node (no node-count field in create wizard).
- `/service/:key` (`ServiceOverviewTab.tsx` gated on `service-redis` label):
  `RedisConnectionSection` (masked password Reveal/Copy, internal/external/VPN
  endpoints, current master endpoint resolved from Sentinel, replica & Sentinel
  endpoint lists) + Topology section listing group nodes (`GetRedisTopology`)
  with **Add node** dialog (`AddRedisDialog`: new node name, box, optional source
  endpoint override for cross-machine master, optional announce host/port,
  PortExposure) → task progress. Route/sidebar maps (`Routes.ts`, `Router.tsx`,
  `Sidebar.tsx`, `MainLayout.tsx`, `serviceNavId.ts` + test, `aasRoutes.ts` +
  test, `serviceProvisioning.ts` prefixes).
- Drop on `/service/:key`: `ServiceLifecycleActions.tsx` currently has only
  Stop/Start/Restart/Reload — add Drop option for `service-redis` labels opening
  `<RedisDropDialog>` danger `ConfirmDialog` (mentions data volume deletion and
  that dropping a replica does not delete master data), calls `DropRedisInstance`
  and navigates via `aasRoutesForLabels`. Extend `ServiceLifecycleActions.test.tsx`.
- Onboarding UI typed card: add `redis` to `ServiceScreen` / `ADOPTABLE_SCREENS` /
  `SUGGESTED_SCREEN_BY_PATTERN` (`SERVICE_PATTERN_REDIS`), `buildRegisterContainerRequest`,
  `AdoptForm` password field (prefill from container env `REDIS_PASSWORD` when
  present, else optional → backend generates), `OnboardReviewScreen` branch.
  Keep `ROLE_CHANGE_TYPED_SCREENS` unchanged (generic-only on role changes).

## Verification

- Unit tests: descriptor resolve, command/port/label overlays (verify input
  request not mutated), Sentinel config rendering, credential parsing from
  `SENTINEL get-master-addr-by-name` output, secret ref helpers, role-change
  rejection, preview labels.
- Real-Docker integration tests (`redis_docker_test.go` or package tests, real
  Docker client, unique names, cleanup): create standalone Redis → write key →
  AddRedisNode creates replica → verify key readable on replica
  (`ROLE`/`GET`) → Sentinel companions running and `SENTINEL get-master-addr-by-name`
  returns master → onboard a plain `redis:7.4` container (with and without
  existing `REDIS_PASSWORD`) preserving its data.
- Live full-loop check by main session: run Velez locally against Docker,
  `CreateRedisInstance` via API, `AddRedisNode`, `GetRedisInstanceCredentials`,
  restart Velez process and verify instances, credentials and topology recover,
  `DropRedisInstance` removes containers/volumes/secrets.
- `golangci-lint run --fix` on touched packages (repo rules: `err = ...` separate
  from `if err != nil`; named struct literals before calls; `wsl_v5` spacing).
