# Kafka-as-a-Service — feature plan

Status: approved (2027-01-01). Product rules: `docs/product-rules/kafka.md`.
Shared contract: `docs/product-rules/as-a-service.md`.

Trello card: `6b3759b8e09312800d8e96a1` (Verv board, InProgress).

## Locked user decisions

- Default create makes **one standalone Kafka node in KRaft mode**
  (`kafka_<bare>`, `process.roles=broker,controller`, no ZooKeeper).
- Multi-node is opt-in after creation via **Add node** attaching new brokers
  to the SAME Kafka cluster (`cluster.id` shared, unique `node.id`), from
  anywhere (local or cross-machine via reachable endpoints).
- Topic CRUD is in scope. v1 uses `PLAINTEXT` security protocol (no SASL password
  minted — AAS §2.3 masked secret applies to non-empty secret fields).

## Already landed in shared Phase 1 (do not re-edit unless needed)

- `api/grpc/kafka_api.proto` (`KafkaAPI`: Create/List/Drop/GetCredentials/
  AddKafkaNode/GetKafkaTopology + Topic CRUD) and `tasks.proto` payloads
  (`CreateKafkaInstanceTaskPayload`, `DropKafkaInstanceTaskPayload`,
  `AddKafkaNodeTaskPayload`).
- Labels: `KafkaInstanceLabel`, `KafkaGroupLabel`, `KafkaClusterIdLabel`,
  `KafkaNodeIdLabel`, `KafkaRoleLabel`, `KafkaControllerExposedLabel`,
  `KafkaNamePrefix` in `verv_labels.go`; `LabelServiceKafka`, `classifySmerdLabels`.
- `SERVICE_PATTERN_KAFKA`, `KafkaPattern` oneof field 22,
  `RegisterContainerTaskPayload` field 48 (`kafka_instance_name`),
  `registerPatternDescriptors` (`SERVICE_PATTERN_KAFKA` → `"kafka"`, image
  `apache/kafka:3.9.1` last segment `kafka` — verify `onboardingServiceType`
  maps image `apache/kafka` to serviceType `"kafka"`).
- Builtin descriptor `builtin/kafka/` (`apache/kafka:3.9.1`, non-secret
  `KAFKA_*` envs incl. `KAFKA_LOG_DIRS=/var/lib/kafka/data`, ports `9092`,
  `9093`, `9094`, volume `/var/lib/kafka/data`, healthcheck
  `kafka-broker-api-versions.sh`). Included in `go:embed`.

## Verified image facts (`apache/kafka:3.9.1` — inspected directly)

- Entrypoint `/etc/kafka/docker/run` → `configure` → `KafkaDockerWrapper setup`
  converts `KAFKA_*` env vars into `/opt/kafka/config/server.properties` and
  formats storage on first boot with `CLUSTER_ID` (and ignores "already
  formatted" on existing volume — so `CLUSTER_ID` MUST be explicitly set and
  MUST match existing volume's cluster.id, never rely on image default fallback
  `5L6g3nShT-eMCtK--X86sw` which `configureDefaults` otherwise injects).
- `process.roles=broker,controller` requires `CONTROLLER` listener present in
  `KAFKA_LISTENERS` and `KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER`.
- `controller.quorum.voters` is client-side voter map `<id>@<host>:<port>`; a
  broker-only node only needs to reach existing voters' controller addresses and
  does NOT itself need its voter address to match node 1's string.
- `kafka-storage.sh random-uuid` outputs a base64 URL UUID (verified output
  format e.g. `0d8FFmIPTAK3IkT1rD7YVg`) — or generate equivalent 22-char base64
  RawURLEncoding of 16 random bytes in Go (`crypto/rand` — deterministic per
  task persisted in payload `cluster_id` and label, never random on each retry!).
- Binaries live in `/opt/kafka/bin/` (`kafka-topics.sh`, `kafka-broker-api-versions.sh`,
  `kafka-cluster.sh`); `kafka-topics.sh --bootstrap-server 127.0.0.1:9092 ...`
  works inside container via `runtime.Exec` (use `Cmd` array, never `sh -c`
  with unescaped user strings). Startup takes ~15–30s (JVM) — healthcheck
  retries and post-deploy polling must allow up to ~120–180s.

## Storage & secrets (S3 label-derived model — NO satellite table, NO password)

- No `storage.Storage` changes, no migrations, no password minted (PLAINTEXT).
- Labels on every Kafka root container (persisted at create; retries read back
  from labels and persisted task payload):
  - `velez.kafka` = full service name `kafka_<bare>` (non-empty).
  - `velez.kafka.group` = group identifier = initial root's bare name (or full
    service name — pick full initial service name or bare consistently and
    document in package consts; bare root name recommended, used to find group
    members by label equality + non-empty `velez.kafka`).
  - `velez.kafka.cluster-id` = KRaft `CLUSTER_ID` base64 UUID.
  - `velez.kafka.node-id` = integer KRaft `node.id` / `KAFKA_NODE_ID` (default
    first node = `1`; AddNode allocates max(existing group node ids)+1 and
    stores in payload `node_id` before deploy so retries reuse it).
  - `velez.kafka.role` = `"broker,controller"` for default combined root,
    `"broker"` for AddNode-created broker-only nodes (or `"broker,controller"`
    if explicitly configured).
  - `velez.kafka.controller-exposed-port` = host port where controller `9093`
    is published on a combined node (allocated on create so cross-machine
    brokers can later reach controller without recreating root).
- List instances via runtime label discovery + `VervServicesService.List`
  (`s3aas` `discoverInstances` pattern); select strictly by `VERV_SERVICE` /
  `KafkaInstanceLabel != ""`, never Docker `name` substring filter.

## Listener & port model

Use two Kafka broker listeners on each node so internal clients, inter-broker
traffic and external host clients all get a working bootstrap without hairpin
surprises:

- `PLAINTEXT` (container port `9092`): `inter.broker.listener.name=PLAINTEXT`.
  Advertised host:
  - Default single node / local group: service network alias `kafka_<bare>`
    (resolvable on environment network by peer brokers and in-network clients).
  - Cross-machine link (explicit `broker_reachable_host` or broker host port
    required): `broker_reachable_host` with published host port for `9092`
    (`broker_exposed_port` in payload / PortBindings on root).
- `EXTERNAL` (container port `9094`): for host-published client access.
  `KAFKA_LISTENERS` must bind both on `0.0.0.0`: e.g. combined:
  `KAFKA_LISTENERS=PLAINTEXT://0.0.0.0:9092,CONTROLLER://0.0.0.0:9093,EXTERNAL://0.0.0.0:9094`;
  broker-only: `PLAINTEXT://0.0.0.0:9092,EXTERNAL://0.0.0.0:9094` (NO CONTROLLER
  listener, NO CONTROLLER in advertised listeners — official `configure`
  script unsets/errors CONTROLLER listener handling for broker-only cleanly).
  `KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://<plainHost>:<plainAdvPort>,EXTERNAL://<extHost>:<extAdvPort>`:
  - `plainAdvPort` = `9092` when `plainHost` is container alias/IP on Docker
    network; = published host port for `9092` when `plainHost` is external host.
  - `extHost` = `advertised_host` if given, else `localhost`; `extAdvPort` =
    published host port for container `9094` (`exposed_port` when published).
  - Publish container `9094` on host port whenever `is_port_published` is true
    (or `port` explicitly provided); leave unpublished (`Ports` excludes 9094 or
    `PortBindings` nil for it) when unpublished. Publish container `9092` on
    host port when cross-machine `broker_reachable_host` set (or `broker_port`
    given) so peer brokers reach it. Publish container `9093` on a dynamic
    allocated host port on combined nodes (record `controller_exposed_port` in
    label and `controller_exposed_port` task field) — bind host port normally
    via port manager (`deployPortHolds` + `newPortReservation`).
  - `controller.quorum.voters`:
    - Default standalone combined node: `<nodeId>@127.0.0.1:9093` (self loopback
      always reaches its own `0.0.0.0:9093` listener — verified good).
    - Broker-only added node: `<existingVoterId>@<controllerEndpoint>` where
      `controllerEndpoint` = explicit `controller_endpoint` if given, else
      `<targetServiceName>:9093` when target and new node share the same Docker
      environment network, else `<targetHost>:<controllerExposedHostPort>`.
      Ensure new node can actually dial `<controllerEndpoint>` (verify via TCP
      check from new container after start / pre-check and surface clear error).

## Backend implementation

### Create job (`internal/jobs/create_kafka_instance.go`, Action `create_kafka_instance`)

Steps:
1. `resolve_kafka_identity`: generate `cluster_id` once (if `payload.ClusterId`
   empty and container label not already present) and store into payload so
   resume reuses it; `node_id` = 1; `group` = bare name.
2. `resolve_kafka_ports`: port holds for `9094` host port (when published /
   `port` given — set `ExposedPort`), `9093` controller host port (allocate
   dynamic host port, persist `ControllerExposedPort`), and `9092` host port
   if requested. Use `PortReservationId` so all ports released on rollback/drop.
3. `deploy_kafka`: resolve `builtin.Read("kafka")` → overlay env (`KAFKA_NODE_ID`,
   `KAFKA_PROCESS_ROLES` = `"broker,controller"`, `CLUSTER_ID`,
   `KAFKA_CONTROLLER_QUORUM_VOTERS`, `KAFKA_LISTENERS`,
   `KAFKA_ADVERTISED_LISTENERS`, and if >=1 node `offsets.topic.replication.factor`
   defaults from descriptor `1`) → volume `<fullName>-data` at `/var/lib/kafka/data`
   → ports per model above (plus `vervonomicon.BindEnvironmentNetwork` for
   internal connectivity to environment network — check how Velez attaches
   environment network in `CreateNewDeploy` when ports unpublished vs published;
   mirror `create_couchdb_instance.go` which attaches env network) → labels →
   `recordDeployBaseline` → `CreateNewDeploy`.
4. `wait_kafka_deploy`: `waitForSmerdDeployAfter` + poll exec
   `/opt/kafka/bin/kafka-topics.sh --bootstrap-server 127.0.0.1:9092 --list`
   until exit 0 (timeout 180s — Kafka JVM slow start).
5. Optional `owner_service` binding (`resource_type = "kafka"`), address sync.

### AddKafkaNode job (`internal/jobs/add_kafka_node.go`, Action `add_kafka_node`)

- Default added node role: **broker-only** (`KAFKA_PROCESS_ROLES=broker`) so
  existing controller quorum and node 1 need NO config change or restart.
- Read target's `cluster_id` from label (`KafkaClusterIdLabel`) or request
  `source_cluster_id` override; new `node_id` = max group node ids + 1
  (persisted in payload). Refuse if new node name collides with an existing
  container/service or `node_id` already present in group (idempotent retry
  reuses same payload values).
- Volume pre-check: fresh volume for new Velez service name (`<fullName>-data`)
  — never reuse another Kafka instance's volume name.
- Build env for new broker:
  - `KAFKA_PROCESS_ROLES=broker`, `KAFKA_NODE_ID=<nodeId>`, `CLUSTER_ID=<clusterId>`
  - `KAFKA_LISTENERS=PLAINTEXT://0.0.0.0:9092,EXTERNAL://0.0.0.0:9094`
  - `KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://<brokerHost>:<brokerPort>,EXTERNAL://<extHost>:<extPort>`
  - `KAFKA_CONTROLLER_QUORUM_VOTERS=<controllerEndpointEntry>` (note for
    broker-only node `controller.quorum.voters` entries use `<voterId>@<addr>`)
  - Keep `KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER` from descriptor env (harmless
    on broker-only, Kafka ignores when role is broker-only — or explicitly set
    only if needed; test on real image).
- Deploy + wait until new broker registers in cluster:
  - Poll exec `kafka-broker-api-versions.sh --bootstrap-server 127.0.0.1:9092`
    and verify broker list from controller (`kafka-cluster.sh` or broker count
    via `/opt/kafka/bin/kafka-broker-api-versions.sh --bootstrap-server
    <targetBootstrap> ` output lists `id N` — parse output and assert new
    `node_id` appears as broker with `<host>:<port>` matching). Poll up to 180s.
- Address sync. Rollback removes only new node container/volume, never target's.

### Topic CRUD & topology & credentials

- `internal/clients/kafka/` — run `/opt/kafka/bin/kafka-topics.sh` via
  `runtime.Exec` with `Cmd` array (no shell interpolation of topic name):
  - List: `--list` (filter out internal topics starting with `__` unless needed),
    then `--describe` (optionally `--topic <name>` per topic or parse combined
    `Topic: <name> PartitionCount: N ReplicationFactor: R ...` lines) → `KafkaTopic`.
  - Create: `--create --topic <name> --partitions <P> --replication-factor <R>`
    (defaults: `partitions` = 1 when 0/nil; `replication_factor` = min(3,
    brokerCount) or 1 when nil/0 — validate `1 <= R <= brokerCount`, error with
    clear message if user sets R greater than live broker count). `owner_service`
    binding `resource_type = "kafka"` optional. Return `user_errors.New` with
    clean stderr on failure.
  - Delete: `--delete --topic <name>` (`--bootstrap-server 127.0.0.1:9092` exec
    inside target container).
  - Choose a running local group member container for exec (prefer target
    instance itself; fall back to any running local broker in same group).
- `GetKafkaInstanceCredentials`: internal bootstrap `<internal host>:<port>`
  (environment-network service address `kafka_<bare>:9092` and/or published
  external `localhost:<exposedPort>` in `external_bootstrap`), VPN bootstrap if
  VCN sidecar present, `security_protocol = "PLAINTEXT"`, `cluster_id`, `group`,
  `broker_bootstrap_servers` = reachable bootstrap endpoints of group members
  (for multi-broker clients). Never invent passwords.
- `GetKafkaTopology`: group brokers from labels (`node_id`, `role`, name,
  bootstrap endpoint, status) — plus live verification optional via
  `kafka-broker-api-versions.sh` output.
- Drop (`internal/jobs/drop_kafka_instance.go`, Action `drop_kafka_instance`):
  mirror `drop_couchdb_instance.go` — `VervServicesService.Remove` with
  `DropRunningInstances: true`, best-effort volume `<service>-data` removal
  (never delete other group members' volumes), config delete, dependencies &
  address book cleanup. Dropping one broker leaves other brokers' data intact.

## Transport & service wiring

- `internal/service/service_manager/kafkaaas/` service implementing
  `service.KafkaService` (`internal/service/service.go` + `Kafka()` on
  `Services`); field + constructor in `internal/service/service_manager/services.go`.
- `internal/transport/kafka_api_impl/` with `Gateway` root `"/api/kafka/"`.
- Jobs registered in `internal/app/custom.go` registry before `SetRegistry`;
  impl appended in `InitApiServer` `AddImplementation`.

## Onboarding backend (typed `kafka`)

- `container_register_kafka.go` mirroring CouchDB pattern on `req.GetKafka()`:
  validate candidate is KRaft Kafka (inspect env `KAFKA_PROCESS_ROLES` or
  `kafka-topics.sh` availability); read `cluster.id` and `node.id` via exec
  `cat <log.dirs>/meta.properties` (parse `log.dirs` from env `KAFKA_LOG_DIRS`
  default `/tmp/kraft-combined-logs` or `/var/lib/kafka/data`) or
  `kafka-cluster.sh cluster-id --bootstrap-server ...` — store `cluster_id`,
  `node_id`, group, role labels on recreate (`RegisteredPatternLabels` cannot
  read exec at label-build time, so pass cluster/node ids via ExtraLabels on
  registration job or `RegisterContainerTaskPayload` — keep labels stamped in
  job after inspect so they carry real values).
- Role-change gate: add `req.GetKafka() != nil` to `validateRecreateFreeRequest`
  rejection. On recreate keep container's existing KRaft envs and listener
  config and data volume binds (preserve `log.dirs` on named volume — warn in
  onboarding UI if `log.dirs` is on ephemeral container path and offer volume
  link via `bind_mount_links`, standard bind→volume flow). Add `req.GetKafka()`
  branch where `register_container.go` handles pattern-specific recreate/env
  (ensure `KAFKA_LOG_DIRS` if moving to volume only when explicit bind link
  maps that path — do not silently relocate `log.dirs` losing data!).

## Frontend (Phase 4)

- List page `/kafka` (`pages/kafka/KafkaPage.tsx`), API `processes/api/kafkaaas.ts`,
  hooks `processes/queries/kafka.ts` (model on `couchdbaas.ts`/`couchdb.ts`),
  route/sidebar maps (`Routes.ts`, `Router.tsx`, `Sidebar.tsx`, `MainLayout.tsx`,
  `serviceNavId.ts` + test, `aasRoutes.ts` + test), `serviceScreen.ts` card +
  `KafkaScreen`, `KafkaIcon` + `serviceHeroIcons.tsx` maps.
- `KafkaScreen`: Name, Environment, BoxSelector, PortExposure, Owner service →
  `TaskProgressScreen` (single node only).
- `/service/:key` `KafkaConnectionSection` (`service-kafka` label): internal
  bootstrap, external bootstrap (when published), VPN bootstrap, `PLAINTEXT`
  badge, cluster id + Copy buttons, brokers table from `GetKafkaTopology` with
  **Add node** dialog (`AddKafkaNodeDialog`: new node name, box, port exposure,
  cross-machine `broker_reachable_host` / `controller_endpoint` / `advertised_host`
  advanced fields) and Topics section (`List/Create/DeleteKafkaTopic` with
  partitions & replication factor inputs and danger `ConfirmDialog` for delete).
  `<AvailableOnboardings serviceType="kafka"/>` on list page;
  `AvailableOnboardings.tsx` `Props.serviceType` union widened.
- Drop on `/service/:key` via `ServiceLifecycleActions.tsx` extension +
  `KafkaDropDialog` danger confirm + `aasRoutesForLabels` navigation (update
  `ServiceLifecycleActions.test.tsx`). `serviceProvisioning.ts` add `"kafka_"`.
- Typed onboarding card (`SERVICE_PATTERN_KAFKA`, `ADOPTABLE_SCREENS`,
  `SUGGESTED_SCREEN_BY_PATTERN`, `KafkaPattern` build in
  `buildRegisterContainerRequest`, minimal adopt form — no password needed for
  PLAINTEXT, `instance_name` default from container/service name). Keep out of
  `ROLE_CHANGE_TYPED_SCREENS`.

## Verification

- Unit tests: listener/advertised env builder for standalone vs cross-machine
  broker-only (assert broker-only has NO `CONTROLLER` listener and `EXTERNAL` is
  present, `KAFKA_LOG_DIRS` always set, `CLUSTER_ID` explicit and non-default),
  node id allocation, base64 UUID format (16-byte → RawURLEncoding, 22 chars),
  `kafka-topics.sh --describe` parser, create topic RF validation, non-mutation.
- Real-Docker tests (written by agent, run by main session): create standalone
  Kafka → produce/consume or create topic & list topics → AddKafkaNode creates
  broker-only node → cluster reports 2 brokers and both have same `cluster.id`
  → create topic with `replication_factor=2` partitions across both brokers
  (`--describe` shows 2 replicas, leader/election healthy) → Drop added broker
  leaves root broker & topics intact. Onboard real `apache/kafka:3.9.1` KRaft
  container preserving topic data.
- Velez restart statelessness check (main session), `golangci-lint run --fix`,
  code style (`err` two lines, named struct literals).
