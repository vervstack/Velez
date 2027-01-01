# ClickHouse-as-a-Service — feature plan

Status: approved (2027-01-01). Product rules: `docs/product-rules/clickhouse.md`.
Shared contract: `docs/product-rules/as-a-service.md`.

Trello card: `6b3759b740573c5a683490ed` (Verv board, InProgress).

## Locked user decisions

- Default create makes **one standalone ClickHouse node** (`clickhouse_<bare>`).
- Multi-node is opt-in after creation via **Add node** on an existing instance,
  with role **Replica** (same shard, replicates data; default) or **Shard**
  (new shard in `remote_servers` for Distributed-table sharding). Nodes can link
  across machines ("from anywhere") using reachable endpoints.
- Embedded ClickHouse Keeper runs inside every Velez ClickHouse container from
  day one (1-node raft on standalone node) so scale-out is seamless.

## Already landed in shared Phase 1 (do not re-edit unless needed)

- `api/grpc/clickhouse_api.proto` (`ClickhouseAPI`: Create/List/Drop/
  GetCredentials/AddClickhouseNode/GetClickhouseTopology + Database CRUD) and
  `tasks.proto` payloads (`CreateClickhouseInstanceTaskPayload`,
  `DropClickhouseInstanceTaskPayload`, `AddClickhouseNodeTaskPayload`).
  Regenerate via `moti g` if any additive proto field must be added.
- Labels: `ClickhouseInstanceLabel`, `ClickhouseGroupLabel`,
  `ClickhouseShardLabel`, `ClickhouseReplicaLabel`, `ClickhouseKeeperIdLabel`,
  `ClickhouseReachableHostLabel`, `ClickhouseNamePrefix` in `verv_labels.go`;
  `LabelServiceClickhouse`, `classifySmerdLabels`.
- `SERVICE_PATTERN_CLICKHOUSE`, `ClickhousePattern` oneof field 21,
  `RegisterContainerTaskPayload` fields 45–47 (`clickhouse_instance_name`,
  `clickhouse_admin_username`, `clickhouse_pending_secret_owner`),
  `registerPatternDescriptors` maps `SERVICE_PATTERN_CLICKHOUSE` → builtin
  `"clickhouse"` (image `clickhouse/clickhouse-server:25.3`, last segment
  `clickhouse-server` — `loadPatternRepositories` maps that repo automatically;
  verify `onboardingServiceType` also maps `clickhouse-server` images to
  `"clickhouse"` serviceType and add explicit repository alias if needed so
  candidate serviceType equals frontend `serviceType="clickhouse"`).
- Builtin descriptor `builtin/clickhouse/` (`clickhouse/clickhouse-server:25.3`,
  ports `8123`, `9000`, `9009`, `9181`, volume `/var/lib/clickhouse`, healthcheck
  `clickhouse-client`). Included in `builtin.go` `go:embed`.

## Storage & secrets (S3 label-derived model — NO satellite table)

- Do **not** change `storage.Storage` or add SQL migrations.
- Facts from container labels, rendered XML inside container, ports, and
  `secrets.Store` (join `VervServicesService.List` like `s3aas`).
- `secrets.Store` scope `"clickhouse"`, keys `"admin_password"` (and `"admin_username"`
  or read username from env `CLICKHOUSE_USER` / label — store username in label
  `velez.clickhouse` value or `CLICKHOUSE_USER` env which persists on container).
  Owner = bare instance name. Helpers in `internal/domain/clickhouse.go`.
- Labels on root container at create (persisted on Docker object):
  - `velez.clickhouse` = full service name `clickhouse_<bare>` (non-empty).
  - `velez.clickhouse.group` = group name (default = initial node's bare name).
  - `velez.clickhouse.shard` = `"1"` by default (uint32 string; `strconv`).
  - `velez.clickhouse.replica` = replica macro name = container/service
    hostname used in `<macros><replica>` and Keeper znodes (use full service
    name `clickhouse_<bare>` — unique within shard and DNS-safe).
  - `velez.clickhouse.keeper-id` = unique integer Keeper `server_id` within the
    Keeper ensemble (standalone node starts at `"1"`; AddNode allocates
    max(existing keeper ids in group)+1 and persists in payload before deploy
    so retries reuse it).
  - `velez.clickhouse.reachable-host` = explicit reachable host override if set.

## Verified ClickHouse Keeper + replication mechanics (tested on 25.3 — follow exactly)

1. Rendered XML at `/etc/clickhouse-server/config.d/velez.xml` attached via
   `configResolver.WriteFile` (`request.Plain`) at create and updated live via
   `runtime.CopyToContainer` + `runtime.Exec` (pattern:
   `select_haproxy_master.go:161-263`, write staging file then atomic
   `mv`/`cp` into `/etc/clickhouse-server/config.d/velez.xml`). Ensure `Plain`
   config is also stored on deploy/upgrade request so recreation keeps it
   (update vervonomicon/plain via service deploy path or re-render from labels).
2. XML structure (NO `default_database_engine` override — leave default `Atomic`):
   - `<listen_host>0.0.0.0</listen_host>` (avoid IPv6 listen warnings).
   - `<keeper_server>`: `<tcp_port>9181</tcp_port>`, `<server_id>` = keeper id,
     `<enable_reconfiguration>true</enable_reconfiguration>` (mandatory!),
     `<log_storage_path>/var/lib/clickhouse/coordination/logs</log_storage_path>`,
     `<snapshot_storage_path>/var/lib/clickhouse/coordination/snapshots</snapshot_storage_path>`,
     `<coordination_settings>` (`operation_timeout_ms` 10000,
     `session_timeout_ms` 30000, `raft_logs_level` warning),
     `<raft_configuration>` with `<server><id>N</id><hostname>...</hostname>
     <port>9234</port></server>` for every group Keeper member.
   - `<interserver_http_host>` = reachable host for port 9009 and
     `<interserver_http_port>9009</interserver_http_port>` (critical: default
     hostname may be unresolvable or loopback for cross-replica part fetch).
   - `<zookeeper>`: `<node><host>127.0.0.1</host><port>9181</port></node>` plus
     `<node>` for every other group Keeper member's reachable client endpoint
     (`host` + `port` 9181 or its published keeper client port). New replica's
     config MUST include existing healthy Keeper client endpoints so its
     ClickHouse server can connect before its own embedded Keeper finishes
     joining raft (prevents startup block on ZooKeeper session init).
   - `<remote_servers><default><shard>` per shard (`shard` index order, each
     `<replica><host>...</host><port>...</port><user>...</user><password>...</password>
     <interserver_http_port>...</interserver_http_port></replica>` — note
     verify exact XML tag for interserver port in `remote_servers` replica: in
     ClickHouse replica config tag is `<interserver_http_port>` or default 9009
     from `<interserver_http_port>` server setting; test `SELECT * FROM
     system.clusters WHERE cluster='default'` and cross-node replication).
     Cluster tag name is fixed `default` so `ON CLUSTER default` works.
   - `<macros><shard>...</shard><replica>...</replica></macros>` per node.
3. Verified data/DDL catch-up on a fresh replica (do NOT rely on auto-create):
   - Query source via `clickhouse-client` for non-system DBs (`system.databases`
     excluding `system`, `information_schema`, `INFORMATION_SCHEMA`, `default`
     when empty) and for each DB:
     - Engine `Replicated`: on new replica execute `SHOW CREATE DATABASE` DDL
       modified with `IF NOT EXISTS` (uses exact 3-arg path from source, e.g.
       `Replicated('/clickhouse/databases/<db>', '{shard}', '{replica}')`).
       Verified: creating same Replicated DB on fresh replica automatically
       creates its `ReplicatedMergeTree` tables and fetches existing rows in seconds.
     - Engine `Atomic`: create DB `Atomic` on replica; for each table in that DB
       whose engine starts with `ReplicatedMergeTree`, run its `SHOW CREATE
       TABLE` DDL verbatim on new replica (preserves explicit ZK path).
   - Also replicate databases created later via `CreateClickhouseDatabase`:
     when `replicated` is true (default), create `ENGINE =
     Replicated('/clickhouse/databases/<db>', '{shard}', '{replica}')` on target
     node AND on all other replica members of the same shard in group (loop over
     same-shard group containers via exec `clickhouse-client`). Omit `replicated`
     default = `true` (proto3 bool with `optional` — `req.Replicated == nil ||
     req.GetReplicated()`). When `replicated=false` create plain DB on target node.
   - AddNode DB sync must run AFTER new replica's Keeper is healthy and tables
     are checked; poll `SELECT count() FROM system.replicas WHERE
     is_leader=1 OR 1` — simpler: poll table existence and `SELECT count()` or
     `system.replicas` `is_readonly = 0` (active replica in Keeper) before
     reporting replication ready.

## Backend implementation

### Create job (`internal/jobs/create_clickhouse_instance.go`, Action `create_clickhouse_instance`)

- Steps: `ensure_clickhouse_secret` (password) → `resolve_clickhouse_ports`
  (HTTP 8123 host port when published via `deployPortHolds` + `newPortReservation`
  persisted `ExposedPort`; native 9000 / interserver 9009 / raft 9234 stay
  internal container ports on same-host by default, with internal container
  address used for `remote_servers`/`interserver_http_host`/`raft_configuration`
  on single node — `<interserver_http_host>` on standalone = container IP on
  environment network or `0.0.0.0`? Must be an address peers can dial: use
  container IP on environment network at create AND update on AddNode via
  `SYSTEM RELOAD CONFIG` so peers get current IP; simpler and robust: use
  container's IP on environment network resolved from inspect at deploy time
  and refreshed by AddNode job before adding peer).
- Render initial `velez.xml` (keeper server_id 1, raft config single entry
  `<hostname>127.0.0.1</hostname><port>9234</port>` or container IP, `<zookeeper>`
  `127.0.0.1:9181`, `remote_servers` `<default>` with shard 1 single replica =
  this node's native endpoint `<reachableHost>:<nativePort>` and user/password,
  `interserver_http_host`, macros shard/replica). For single-node standalone
  `<interserver_http_host>` use container's environment-network IP (inspect)
  or service DNS name `clickhouse_<bare>` (Docker DNS on environment network
  resolves `clickhouse_<bare>` — verify Velez sets network alias to service
  name; S3 uses `domain.S3ServiceName` as Docker DNS name, so
  `clickhouse_<bare>` works for same-network peers).
- Attach XML via `configResolver.WriteFile` + credentials env via `WriteEnv`/
  `setRequestEnv` (`CLICKHOUSE_USER` default `default`, `CLICKHOUSE_PASSWORD`,
  `CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT=1`). Labels set (group, shard=1,
  replica, keeper-id=1). `recordDeployBaseline` → `CreateNewDeploy` →
  `waitForSmerdDeployAfter` → poll `SELECT 1` via exec `clickhouse-client`
  until ready AND `system.zookeeper_connection` connected (verify Keeper ready).

### AddClickhouseNode job (`internal/jobs/add_clickhouse_node.go`, Action `add_clickhouse_node`)

Roles: `"replica"` (default) joins target's shard (`shard = target.shard`,
`replica` macro = new full service name, new unique `keeper_server_id`).
`"shard"` creates new shard number = max(existing shard numbers in group)+1,
new replica macro, new `keeper_server_id` (all group nodes participate in ONE
shared embedded Keeper ensemble — Keeper quorum coordination across shards is
standard and avoids needing a second keeper cluster per shard).

Cross-machine vs same-machine reachability:
- Compute member peer endpoints (`native host:port` for `remote_servers`,
  `interserver host:port` for part fetch / `interserver_http_host`, Keeper
  raft `host:port` for 9234, Keeper client `host:port` for 9181):
  - If `reachable_host` explicitly set on request (cross-machine): publish
    native 9000, interserver 9009 and raft 9234 on root host ports (allocated via
    port manager or request's `native_port`/`interserver_port`/`raft_port`) and
    use `<reachable_host>:<publishedHostPort>` for those peer-facing fields.
  - Else same-host: use internal container network address (container IP on
    environment network or `<serviceName>` network alias) and container ports
    9000/9009/9234/9181 directly — no host publishing needed for peers.
- Steps:
  1. Validate target/group membership & admin password (target's stored secret
     or `source_admin_password` from pending `secrets.Store` ref for remote
     source — transport stores pending ref, never in task payload). All new
     Velez nodes use same admin username & password as group root so
     `remote_servers` user/password auth works uniformly. Store new node's own
     `secrets.Store` ref.
  2. Resolve new node host ports & build its initial `velez.xml` (all current
     group Keeper members + self in `raft_configuration`; `zookeeper` listing
     existing reachable Keeper client endpoints + loopback `127.0.0.1:9181`;
     `remote_servers` with all existing group members + new node in its shard;
     `interserver_http_host` = new node's reachable interserver host; macros).
  3. Update rendered `velez.xml` on all existing local group members via
     `runtime.CopyToContainer` (staging path then atomic install with `sh -c
     'cp ... && mv ...'` as root/clickhouse user) and run `SYSTEM RELOAD CONFIG`
     via `clickhouse-client` exec on each. (For members on OTHER machines not
     in local Docker runtime, document/return clear error if Velez cannot reach
     their runtime unless using `source_http_url` — Velez only execs into local
     Docker containers; local group members are found via local runtime labels.)
  4. `recordDeployBaseline` → `CreateNewDeploy` for new node →
     `waitForSmerdDeployAfter`.
  5. Find current Keeper leader among local group Keepers (exec `clickhouse
     keeper-client --host 127.0.0.1 --port 9181 -q "flwc srvr"` — note 4lw via
     keeper-client syntax `flwc srvr` or shell `echo srvr | clickhouse-keeper-client`;
     verified working: `echo 'flwc srvr' | clickhouse keeper-client --host
     127.0.0.1 --port 9181 --no-confirmation` — simpler and verified: run
     `printf 'flwc srvr\nquit\n' | clickhouse keeper-client ...` or query
     `system.keeper_server`? Use keeper-client `flwc` piped via `sh -c`, parse
     `Mode: leader`; fallback: run `reconfig` and on error try next member).
  6. On leader run once: `reconfig ADD "server.<keeperId>=<raftHost>:<raftPort>"`
     via `printf 'reconfig ADD "server.%d=%s:%d"\n' | clickhouse keeper-client
     --host 127.0.0.1 --port 9181 --no-confirmation` (verified syntax: output
     lists `server.N=...;participant;1`). Do NOT restart new or existing nodes.
     Never issue a second `reconfig ADD` for the same id if it already appears in
     `flwc srvr`/config (`printf 'get ...'` not needed — check `reconfig ADD`
     error output or check `system.zookeeper` `/keeper`? Simplest: before ADD
     check leader's `raft_configuration` from `config`? Skip duplicate check
     on first run; on task retry if new node Keeper already joined
     (`SELECT 1` on new node succeeds AND `system.zookeeper_connection` connected
     AND `keeper_client` `ls "/"` works) skip `reconfig ADD` and proceed to DB sync).
  7. Poll new node `clickhouse-client -q "SELECT 1"` + `SELECT count() FROM
     system.zookeeper_connection WHERE ...` until healthy (timeout 180s).
  8. For role `replica`: run verified DB/table catch-up DDL from source DB
     (`SHOW CREATE DATABASE` with `IF NOT EXISTS` for `Replicated` DBs; `Atomic`
     DB + `SHOW CREATE TABLE` for `ReplicatedMergeTree` tables — execute via
     `clickhouse-client --multiquery` or one query per statement via
     `runtime.Exec` stdin? `clickhouse-client` reads query from `-q` string
     arg — careful with shell escaping: pass args as `[]string` exec `Cmd` array
     (`container.ExecOptions{Cmd: []string{"clickhouse-client", "--user", ...,
     "--password", ..., "-q", ddl}}`) so NO shell escaping issues and password
     never parsed by shell!). Wait until `system.replicas` for new replica's
     tables has `is_readonly = 0` and rows match source count (poll up to 180s;
     if source table is huge beyond window, require replica active and
     replication queue draining — record clear status).
  9. Address book sync. Rollback on failure removes new node container/volume
     best-effort without touching existing members' data.

### Drop (`internal/jobs/drop_clickhouse_instance.go`, Action `drop_clickhouse_instance`)

Mirror `drop_couchdb_instance.go`/`drop_s3_instance.go`: `VervServicesService.Remove`
with `DropRunningInstances: true`, best-effort volumes, delete `secrets.Store`
refs, config delete, dependencies/address book cleanup. Dropping a replica
removes its own data volume only, not peers'. Optionally warn/note in UI when
dropping a Keeper voter that Keeper quorum changes require care (v1: user
drops replicas from last-added; document in drop dialog text).

## Engine client & RPC specifics

- `internal/clients/clickhouse/` — admin SQL via exec `clickhouse-client
  --format JSONEachRow` (parse JSON lines with `encoding/json` — avoids HTTP
  port exposure and network routing issues from Velez process to unpublished
  containers!). Also support HTTP API via `net/http` for published/remote
  `source_http_url` (`POST` query body, Basic auth with username/password) for
  cross-machine sources and DB CRUD when remote. Exec `clickhouse-client` is
  primary for local Velez containers (works even with unpublished ports —
  crucial for `make serve-sc` / Velez outside container network).
- List/Drop/GetCredentials/Topology: S3 label-derived pattern; `List` returns
  `display_name` (bare), `port` (container HTTP 8123), `exposed_port`, group,
  shard, replica, admin username, `provisioning` tasks from create/drop/add
  actions (check `provisioning.List` signature and include all in-flight action
  names so AddNode rows also appear or merge).
- Database CRUD: exclude system DBs on list; validate database name
  (identifier chars `[a-zA-Z0-9_]+` or backtick-quote safely with escaping);
  `CreateClickhouseDatabase` with `replicated` default true creates on all
  same-shard group replicas via exec `clickhouse-client` (and `owner_service`
  binding if provided); `DeleteClickhouseDatabase` drops on all same-shard group
  replicas (`DROP DATABASE IF EXISTS ...` — for Replicated DB dropping on one
  replica removes ZK entry, also run on replicas to clean local metadata if
  needed — use `DROP DATABASE IF EXISTS \`<name>\` SYNC` on target or per
  replica `DROP DATABASE IF EXISTS`). Return clear `user_errors` on engine error.
- Transport `internal/transport/clickhouse_api_impl/` (`("/api/clickhouse/",
  mux)`), service `ClickhouseService` in `internal/service/service.go` +
  `Clickhouse()` on `Services` + `ServiceManager` wiring in `services.go`,
  jobs & transport registration in `internal/app/custom.go`.

## Onboarding backend (typed `clickhouse`)

- Mirror CouchDB onboarding: `container_register_clickhouse.go` dispatch on
  `req.GetClickhouse()`, `validateRegisterPatterns`, `previewPattern` →
  `SERVICE_PATTERN_CLICKHOUSE`, `RegisteredPatternLabels` (`ClickhouseInstanceLabel`,
  `VERV_SERVICE`, `DisplayNameLabel`, default group/shard/replica/keeper-id
  labels `1`/`<serviceName>`/`"1"`).
- Verify credentials pre-recreate via exec `clickhouse-client --host
  <containerIP or 127.0.0.1> --user ... --password ... -q "SELECT 1"` inside
  candidate container (`ExecInspectedContainer` — see §6 rule; ClickHouse
  `default` user from localhost in container may be allowed by default config,
  verify with password supplied or user-provided). Read `CLICKHOUSE_USER`/
  `CLICKHOUSE_PASSWORD` from container env as fallback prefill. Pending secret
  scope `"clickhouse-onboarding-pending"` via field 47, final scope `"clickhouse"`.
- Add `req.GetClickhouse() != nil` to role-change rejection in
  `validateRecreateFreeRequest`. Ensure recreated container gets embedded Keeper
  config XML + env so onboarded node becomes standard Velez ClickHouse node
  (attach `velez.xml` via create/upgrade `Plain` config on recreation job —
  follow `register_container_couchdb.go` and `ExtraEnv` pattern; test job chain
  preconditions on real-shaped inspect with binds and published ports per §6
  payload ↔ job-graph contract rule).

## Frontend (Phase 4)

- List page `/clickhouse` (`pages/clickhouse/ClickhousePage.tsx`), sidebar/route
  maps (`Routes.ts`, `Router.tsx`, `Sidebar.tsx`, `MainLayout.tsx`,
  `serviceNavId.ts` + test, `aasRoutes.ts` + test), `serviceScreen.ts` product
  card + screen, hero icon (`ClickhouseIcon` + `serviceHeroIcons.tsx` +
  `PRODUCT_SCREEN_HERO_ICONS`), `clickhouseaas.ts` API service +
  `processes/queries/clickhouse.ts` React Query hooks (model on `couchdbaas.ts`).
- `ClickhouseScreen` create wizard (Name, Environment, BoxSelector, optional
  Admin username default `default`, PortExposure, Owner service) →
  `TaskProgressScreen`. Single node only in create.
- `/service/:key` Connection section (`ClickhouseConnectionSection`, gated on
  `service-clickhouse`): masked password Reveal/Copy, internal/external/VPN HTTP
  URLs, TCP native endpoints, web console link (`web_ui_url` → `http://.../play`
  or ClickHouse embedded Play UI — `/play` exists in 25.x), topology section
  (`GetClickhouseTopology` shards/replicas table) with **Add node** button +
  `AddClickhouseNodeDialog` (role choice `Replica`/`Shard` default `Replica`,
  new node name, box, port exposure, cross-machine overrides `reachable_host`,
  `raft_reachable_host` and host ports) and Databases tab/section (`List/
  Create/DeleteClickhouseDatabase`, danger `ConfirmDialog` for delete naming DB
  and data loss). Add `<AvailableOnboardings serviceType="clickhouse"/>` on page.
- Drop on `/service/:key`: extend `ServiceLifecycleActions.tsx` for
  `service-clickhouse` label with `ClickhouseDropDialog` danger confirm →
  Drop mutation → navigate `aasRouteForLabels`. Update test.
- Typed onboarding card (`SERVICE_PATTERN_CLICKHOUSE`, `ADOPTABLE_SCREENS`,
  `SUGGESTED_SCREEN_BY_PATTERN`, `AdoptForm` username/password fields with env
  prefill, `buildRegisterContainerRequest` building `clickhouse` oneof,
  `OnboardReviewScreen` wrapper). Keep out of `ROLE_CHANGE_TYPED_SCREENS`.
  `AvailableOnboardings.tsx` `Props.serviceType` union add `"clickhouse"`.
  `serviceProvisioning.ts` prefixes add `"clickhouse_"` (and `"redis_"`,
  `"kafka_"` — coordinate or each branch adds its own prefix cleanly).

## Verification

- Unit tests: XML renderer (raft members, zookeeper nodes, remote_servers
  shards/replicas, XML escaping of passwords via `encoding/xml` — never raw
  `fmt.Sprintf` unescaped password into XML!), identifier validation, label
  parsing, DB sync DDL transform (`CREATE DATABASE` → `CREATE DATABASE IF NOT
  EXISTS`), secret refs, request non-mutation.
- Real-Docker integration tests (main session executes; agents write code +
  pure unit tests and ensure `go build` / non-Docker unit tests pass with
  `GOCACHE=/tmp/velez-go-cache`): standalone create → create Replicated DB +
  insert rows → AddNode replica → verify rows appear on new replica and new
  insert replicates both ways → AddNode shard → `SELECT ... FROM system.clusters
  WHERE cluster='default'` shows 2 shards → Database CRUD → Drop replica leaves
  master intact.
- Velez restart persistence check (main session live), `golangci-lint run --fix`,
  code style rules (`err` two lines, named struct literals).
