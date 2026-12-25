# HAProxy for CouchDB — implementation plan and migration runbook

Status: implemented (`CouchdbBackend` uses `protojson` `MarshalJSON`/`UnmarshalJSON`
for jobs-engine `encoding/json` round-trips, like `PgBackend`). Product decisions
locked 2026-12-25 (`docs/product-rules/haproxy.md`).
User decisions:
- All three roles supported for CouchDB backends: Primary (active), Backup, Balanced.
- Dedicated `CouchdbBackend` message + role enum in proto (`PgBackend` untouched).
- `SelectHaproxyMaster` for CouchDB is traffic-only (no pause/stop/replication).
  User handles write pauses manually (Velez service Stop) during cutover.

## Environment baseline (verified read-only)

- `sc` (192.168.1.44): Velez `v0.1.175-rc`. Onboarded CouchDB container
  `obsidian-couchdb` (`VERV_SERVICE=couchdb_obsidian-couchdb`, label
  `velez.couchdb=true`), named volumes `obsidian-couchdb_opt_couchdb_data` and
  `obsidian-couchdb_opt_couchdb_etc_local.d`. Its network namespace belongs to
  Tailscale container `obsidian-couchdb-ts` (`network_mode: container:<ts id>`,
  tailnet hostname `obsidian-couchdb`). Neither `obsidian-couchdb` nor
  `obsidian-couchdb-ts` currently publishes 5984 on host (`PortBindings={}`),
  so CouchDB is reachable via its Tailscale IP:5984 and inside the shared
  network namespace on `obsidian_default`.
  `GET /_up` returns 200 without auth.
- `rf` (185.77.136.25, `ssh rf` works): Velez `vervstack/velez:v0.1.168-rc`
  (`couchdb_api.proto` is already in tag `v0.1.168-rc`). Host port 5984 is free.
  Running containers: `velez` (port 53890) and `web` (nginx on 80/443). Docker
  networks include `verv`. To run the new CouchDB HAProxy on `rf`, `rf`'s Velez
  must be upgraded to the RC containing this feature (requires user approval).

## Proto changes (`api/grpc/haproxy_api.proto`, strictly additive)

- Enum `HaproxyEngine { HAPROXY_ENGINE_POSTGRES = 0; HAPROXY_ENGINE_COUCHDB = 1; }`.
- `CreateHaproxyInstance.Request` (existing fields 1..9 untouched):
  - `HaproxyEngine engine = 10;`
  - `repeated CouchdbBackend couchdb_backends = 11;`
- Messages:
  ```proto
  message CouchdbBackend {
    string name = 1;
    oneof source {
      string velez_service = 2;
      HaproxyConnectionTarget.Endpoint endpoint = 3;
    }
    CouchdbBackendRole role = 4;
    HaproxyConnectionTarget connection_target = 5;
    optional string environment = 6;
  }
  ```
  With dedicated `enum CouchdbBackendRole { COUCHDB_PRIMARY = 0; COUCHDB_BACKUP = 1; COUCHDB_BALANCED = 2; }`.
- `HaproxyInstance`: add `HaproxyEngine engine = 7;` (`master_pg_instance` stays
  empty for CouchDB instances).
- `SelectHaproxyMaster.Request`: add `string couchdb_backend_name = 3;`
  (`name` field 1 and `master_pg_instance` field 2 unchanged).
- New RPC `ValidateCouchdbBackend(ValidateCouchdbBackend.Request) returns (...)`:
  request `{ CouchdbBackend backend = 1; optional string sidecar_container_id = 2; }`,
  response `{ bool ok = 1; string error_message = 2; }` with HTTP annotation
  `post: "/api/haproxy/validate-couchdb-backend"`.
- `tasks.proto`: `SelectHaproxyMasterTaskPayload` — no new field required if
  `Request.couchdb_backend_name` carries the target and `Environment`,
  `ContainerId`, `Port` stay populated. `CreateHaproxyInstanceTaskPayload`
  reuses `Request` (already carries `engine` and `couchdb_backends`).
- Regenerate with pinned toolchain (`moti g` after confirming versions in
  `tools/codegen-versions.txt`).

## Backend changes

- `internal/domain/haproxy.go` + `internal/domain/labels/verv_labels.go`:
  `HaproxyEngineLabel = "velez.haproxy-engine"`, `HaproxyCouchdbEngine = "couchdb"`,
  `HaproxyDefaultCouchdbPort = 5984`, metadata filename constant
  `HaproxyBackendsMetaPath = "/usr/local/etc/haproxy/velez-backends.json"`.
- `internal/service/service_manager/haproxyaas/service.go`:
  - `CreateInstance` validates `name`/`port` as today; when `engine == COUCHDB`
    skip PG lookup paths, require >=1 valid `couchdb_backends` (unique
    `name`, valid endpoint/service source, valid role) and allow manual
    endpoints. `GetByName` existence check and `EnqueueReplacing` unchanged.
  - `List`/`discovery` (`haproxyaas/discovery.go`): read `velez.haproxy-engine`
    label into `HaproxyInstance.engine`; leave `master_pg_instance` empty for
    CouchDB (or derive current non-backup active server from metadata for UI).
  - `SelectMaster`: when instance label says CouchDB, validate
    `couchdb_backend_name` non-empty, require running HAProxy container, enqueue
    `SelectHaproxyMaster` with existing `payload` fields (store target name in
    `Request.couchdb_backend_name`); do NOT call `ResolveMasterSelection` PG
    logic or require old master healthy.
- `internal/jobs/create_haproxy_instance.go` and `internal/jobs/haproxy_backends.go`:
  - Branch on `request.GetEngine()`: CouchDB uses new `couchdbHaproxyTemplate`
    (`mode http` in defaults/listen, `bind *:{{.Port}}` with container listener
    5984 default, `option httpchk GET /_up`, `http-check expect status 200`,
    timeouts from product rule, `balance roundrobin` when any backend is
    `BALANCED`, `server <name> <host:port> check` with ` backup` when role is
    `BACKUP`, no user/password comments).
  - Reuse existing port-hold/deploy/baseline/await-stable steps. Persist
    backend descriptors (name, address, role, original source/target) into
    `velez-backends.json` written to config volume via `configResolver`
    alongside `haproxy.cfg`, and set label `velez.haproxy-engine=couchdb`.
  - Backend resolution (`resolveCouchdbHaproxyBackend`): Velez service source
    resolves service by name / `velez.couchdb` label (never bare Docker name
    substring filter; pick by label) and container port `5984`; manual endpoint
    uses `connection_target` (`docker_network`, `public_endpoint`,
    `tailscale_endpoint`) and joins shared Docker network or VCN sidecar the
    same way `resolveOwnHaproxyBackend` does. Note: for CouchDB containers in
    `network_mode: container:<other>` (like `obsidian-couchdb` sharing
    `obsidian-couchdb-ts` namespace), resolve the network-namespace owner
    container for shared-network/IP checks and listener port (ports belong to
    the namespace owner).
- Backend validation (`ValidateCouchdbBackend` in
  `internal/transport/haproxy_api_impl/`): HTTP GET `http://<addr>:<port>/_up`
  expecting 200 from the HAProxy target network namespace (via HAProxy/sidecar
  exec curl or Velez HTTP client on shared Docker network — real network call,
  no PG probe image).
- Master switch for CouchDB (`internal/jobs/select_haproxy_master.go`):
  - Branch `BuildJobs`: CouchDB skips `validateHaproxyMasterJob` PG lookup and
    `haproxyMasterUsername`; instead `stageHaproxyCouchdbConfigJob` loads
    `velez-backends.json` (or current backends from metadata) + current
    `haproxy.cfg`, re-renders `couchdbHaproxyTemplate` with chosen backend as
    active non-backup (`PRIMARY`) and other originally-active peers as `backup`
    unless instance is `BALANCED` mode, then reuses `checkHaproxyConfigJob`,
    `reloadHaproxyJob` (atomic rename + `SIGUSR2`), and `awaitHaproxyStableJob`
    unchanged. Update metadata JSON active backend on install step so
    subsequent switches and restarts are consistent.

## Frontend changes (`pkg/web/Velez-UI`)

- `src/dialogs/CreateHaproxyInstanceDialog/`:
  - `haproxyWizardContext.ts`: add `engine: 'postgres' | 'couchdb'` (default
    `'postgres'`), `couchdbBackends: CouchdbBackend[]`, default listener/host
    port placeholder `5984` for CouchDB vs `5432` for PG.
  - `InstanceScreen`: engine selector (PostgreSQL default, CouchDB); existing
    name/box/port exposure controls reused.
  - New `CouchdbScreen` (replacing `PostgresScreen` on step 2 when engine is
    CouchDB): rows of backends with `Name`, source (`Velez CouchDB service`
    dropdown from `ListCouchdbInstances` or manual host/port endpoint),
    connection target (reuse existing target/endpoint inputs), and role select
    `Active` / `Backup` / `Balanced` (`PRIMARY`/`BACKUP`/`BALANCED`). Default
    first row role `PRIMARY`, subsequent `BACKUP` (migration-friendly default).
    Include `ValidateCouchdbBackend` button per backend row.
  - Reuse `VcnSetupScreen` and `CreateHaproxyProgress` unchanged; `createRequest`
    sends `engine` and `couchdbBackends` (and omits `backends`/`masterPgInstance`
    for CouchDB).
- `src/pages/haproxy/` (`HaproxyPage`, `HaproxyInstanceRow`): show engine badge
  (`PG` / `CouchDB`), port as today; keep Drop off list page.
- Service page HAProxy actions / master-switch dialog: for CouchDB instance
  render "Switch active backend" listing configured backend names from
  `couchdb` backends metadata (or instance summary), with hint text from
  `docs/product-rules/haproxy.md`, calling `SelectHaproxyMaster` with
  `couchdbBackendName`. On CouchDB service page optionally show HAProxy
  instances currently listing this service (`ServiceProxyButton` is outbound
  HTTPS_PROXY and must NOT be reused for this — update
  `docs/product-rules/as-a-service.md` checklist item that currently says
  "For HTTP engines, verify HAProxy exposure via `ServiceProxyButton`").

## Product docs before code

- `docs/product-rules/haproxy.md` — rules file (created with plan).
- Link from `AGENTS.md` Product rules list and fix `as-a-service.md` line ~381
  checklist reference (`ServiceProxyButton` sets outbound proxy, not HAProxy
  exposure).

## Verification

- Unit tests:
  - PG `haproxyConfigTemplate` rendering golden test unchanged byte-for-byte.
  - CouchDB template: `mode http`, `httpchk GET /_up`, expected 200, `backup`
    flag on BACKUP, `balance roundrobin` for BALANCED, long-poll timeouts, no
    credentials or `pgsql-check` strings.
  - `replaceCouchdbActiveBackend` keeps all backends, moves active flag to
    requested backend, works when current/old backend is stopped (pure
    function — no reachability check).
  - Validation tests for `CreateInstance` and `SelectMaster` CouchDB branches.
- E2E (`tests/e2e`, add `suite_haproxy_couchdb_test.go` to a group in
  `tests/e2e/groups.yaml`; run ONLY `make e2e-group GROUP=<group>`):
  - Real Docker: start two CouchDB containers (`t.Parallel()` with unique
    suffixes per AGENTS.md) on a user-defined Docker network.
  - Create CouchDB HAProxy with Active=A, Backup=B, published port.
  - Assert `GET /_up` and a test DB write/read through HAProxy host port hit A.
  - Stop container A → within `inter`/`fall` health check window requests hit B.
  - Start A again; call `SelectHaproxyMaster` to switch active to B → HAProxy
    container ID unchanged (`SIGUSR2` reload, no recreation), traffic goes to
    B; stop B or switch back to A while A state changes to prove switching
    does not require old master healthy.
  - Run existing HAProxy PG group (`suite_haproxy_balancer_test.go`) to verify
    no PG regressions; Drop removes container, config volume, port hold.
- Lint/type checks: `golangci-lint run` (standalone, never parallel with edits),
  `go test` non-e2e (pre-commit hook), `cd pkg/web/Velez-UI && bunx tsc -b &&
  bunx vitest run src/dialogs src/pages/haproxy`.

## Operator runbook for `sc` → `rf` CouchDB cutover (Artel / Obsidian)

1. Create continuous native CouchDB replication `sc → rf` (per database:
   `obsidian`, `alex_skilled_personal_vault`, `olga_okladnikova-my_notes-vault`,
   plus any user vault DBs; include `_users` or recreate matching non-admin
   users/passwords on `rf` if clients authenticate with non-admin users).
   - Point replication `source` and `target` DIRECTLY at each CouchDB URL —
     never through HAProxy (keeps replication immune to frontend switches).
   - Run pull replication initiated on `rf` so only `rf → sc:5984` reachability
     is needed (e.g. `sc` Tailscale URL from Velez CouchDB VPN URL since port
     5984 is not published publicly on `sc`).
   - `etc/local.d` ini settings are NOT replicated by CouchDB — copy custom ini
     files into `rf`'s config volume if any exist on `sc`.
2. Upgrade `rf` Velez to the RC containing CouchDB HAProxy (ask user first).
3. Create CouchDB HAProxy on `rf` (name e.g. `couchdb-main`):
   - Backend 1 `sc`: manual endpoint = `sc` Tailscale IP (or reachable address
     of `obsidian-couchdb` namespace) port `5984`, role `PRIMARY`. HAProxy
     container must be able to route to that Tailscale IP — attach HAProxy's
     VCN/Tailscale sidecar or use `tailscale_endpoint` so the target network
     path exists inside HAProxy's network namespace.
   - Backend 2 `rf`: Velez CouchDB service (or manual endpoint) on `rf`,
     container port `5984`, role `BACKUP`.
   - Publish listener port `5984` on `rf` host (verified free) or expose on
     Docker network `verv` if Artel shares that network.
4. Switch Artel's CouchDB URL to HAProxy URL once, before migrating
   (`http://<rf-address>:5984` with `sc`'s credentials, which match `rf` only
   after `_users`/user setup in step 1). If Artel runs with outbound
   `HTTPS_PROXY` configured, add the HAProxy host/IP to Artel's `NO_PROXY`
   bypass list. Consider pointing Obsidian LiveSync clients' remote URLs at the
   HAProxy URL too so clients do not need URL edits at cutover.
5. Cutover window (no HAProxy redeploy, Artel URL unchanged):
   - Let continuous replication catch up (check `_active_tasks` / Fauxton
     replication history backlog near zero).
   - Pause Artel writes briefly (e.g. stop Artel service in Velez for the
     1–2 minute cutover — cleanest write freeze without partial in-flight
     requests) while leaving `sc` CouchDB RUNNING so final replication deltas
     can still be read from `sc`.
   - Confirm final replication pass completed (`sc` must be up for CouchDB
     replication to read its last changes; stopping `sc` first would pause the
     source of final sync).
   - In Velez UI run **Switch active backend** on the CouchDB HAProxy to `rf`
     (HAProxy `SIGUSR2` reload flips traffic without dropping connections
     abruptly; with `sc` healthy HAProxy does not fail back automatically as
     long as the re-rendered config marks `rf` non-backup and `sc` backup).
   - Verify Artel reads/writes against `rf` through HAProxy, then manually Stop
     `obsidian-couchdb` in Velez (`sc`) for the remainder of the migration /
     rollback hold. Old `sc` container stays intact for rollback (switch
     active backend back to `sc` after restarting it — rollback only safe if
     no diverging writes happened on `rf` in the meantime).
