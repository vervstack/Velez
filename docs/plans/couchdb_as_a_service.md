# CouchDB-as-a-Service — AAS domain scoping & product description

Date: 2026-12-16. Status: implemented and verified locally end-to-end; awaiting manual onboarding check on `ssh sc`.
Follows the domain-wide contract in [docs/product-rules/as-a-service.md](../product-rules/as-a-service.md).

## Goal

Add **CouchDB as a Service** to Velez by reusing the existing As-A-Service (AAS)
building blocks rather than building a parallel provisioner. This document
describes the AAS domain as it exists today, inventories the shared parts, and
defines the proposed CouchDB product scope.

---

## 1. What "As A Service" means in Velez

An AAS instance is **a normal Velez service with a typed management surface on top** —
not a separate runtime concept.

Every AAS instance gets `velez.services`, `velez.deployment_specifications` and
`velez.deployments` rows and is launched by the ordinary deploy watcher →
`create_smerd` path. Status, logs, metrics, environment, image upgrades and deploy
history come from the existing service layer and the `/service/:key` page.

The AAS layer adds only what is specific to that engine:

1. **Create / list / drop API + jobs** — validates input, generates admin
   credentials, resolves ports, deploys the builtin descriptor, and cleans up on drop.
2. **A dedicated list page + create dialog screen** — e.g. `/postgres`, `/s3`,
   `/container-registry`, `/runners`, `/haproxy`, `/webservers`, `/dinds`.
3. **On-demand credential reveal** — one dedicated RPC resolves the secret; list
   endpoints never carry passwords.
4. **Optional engine-specific resources** — S3 has buckets/keys, Postgres has
   replication + HAProxy failover, Runners have provider config/reregistration.
5. **Optional owner-service binding** — `velez.service_resources` links an app to
   the instance it consumes (`resource-<type>`).

### Existing AAS implementations compared

| Type | Service prefix | Cluster storage | Single-node (no Postgres) source of truth | Configuration | Lifecycle jobs |
|---|---|---|---|---|---|
| **Postgres** (`pgaas`) | `pgaas_` | `velez.pg_instances` satellite table (`service_id` FK) + `velez.secrets` | Container labels (`velez.pgaas`), env (`POSTGRES_*`), ports + pending in-memory bridge | Env vars overlaid at deploy time | `create_pg_instance`: ensure secret → deploy → wait → upsert row → bind owner |
| **Container Registry** (`registryaas`) | `cr_` | `velez.registry_instances` + `velez.secrets` | Labels (`velez.registryaas.*`), volume-mounted `htpasswd` | `htpasswd` file written into volume via `copy_to_volume` job | `create_registry_instance`: creds → ports → htpasswd → deploy (+ optional UI sidecar) → wait → rows |
| **S3 / Garage** (`s3aas`) | `s3_` | No instance table; labels + `velez.secrets` + container config | Same — Docker labels/ports/config are the system of record in both modes | `garage.toml` written via `ServiceConfigResolver.WriteFile`; secrets in env | `create_s3_instance`: secrets → port holds → deploy → wait → apply Garage layout → optional WebUI sidecar → sync addresses |
| **Adjacent** (Runners, HAProxy, WebServer, DinD) | `github_runner_`, `gitlab_runner_`, `haproxy_`, … | `velez.runners`, or label/config-derived | Labels + container config/env | Provider config, HAProxy/nginx config files, sysbox runtime | Same `EnqueueReplacing` + `create_*` / `drop_*` handler pattern |

---

## 2. Shared AAS building blocks to reuse for CouchDB

### Backend

1. **Builtin vervonomicon descriptor**
   `internal/service/service_manager/vervonomicon/builtin/couchdb/{vervonomicon,deployment}.yaml`,
   added to the `go:embed` list in `builtin/builtin.go`. Carries **shape only**:
   pinned `couchdb:<version>` image, port `5984`, data volume (`/opt/couchdb/data`),
   `/_up` healthcheck, `restart: unless_stopped`, default `small` box.
   Per `docs/features/pgaas_and_registry_plugin.md`, **no credential ever lives in a
   descriptor file** — `COUCHDB_USER` / `COUCHDB_PASSWORD` are overlaid on the
   resolved `CreateSmerd.Request` at deploy time.
2. **Descriptor → `CreateNewDeploy` overlay**
   Mirror `pgaas/pgdeploy/descriptor.go` and `jobs/resolveS3Descriptor`:
   `builtin.Read` → `vervonomicon.MergeEnvironment` → set `SourceKindBuiltin`, box,
   unique volume name, exposed/unpublished port → `NewBoxResolver(boxes).ResolveRequest`
   → overlay name, labels (`VERV_SERVICE`, `DisplayNameLabel`, type label), env/config
   → `VervServicesService.CreateNewDeploy`. The existing deploy watcher provisions the
   container; the AAS job waits on it via `recordDeployBaseline` + `waitForCreateSmerd`.
3. **Durable create/drop jobs (`internal/jobs/`)**
   `create_couchdb_instance` and `drop_couchdb_instance`, registered in
   `internal/app/custom.go`. Enqueued with `jobsEngine.EnqueueReplacing(ctx, name, action, payload)`
   so the RPC returns immediately and the UI watches `TasksApi.WatchTask(name, action)`.
   - **Payloads** live in `api/grpc/tasks.proto` and must stay free of `oneof`
     fields (`encoding/json` round-trip rule in `docs/jobs_engine.md`). Generated
     secrets go to `secrets.Store` via an idempotent `ensureSecret` step, never into
     regenerated task state.
   - **Ports** reuse the port manager (`deployPortHolds` + `PortReservationId`),
     persisted once resolved so a resumed task reuses the same host port.
   - **Drop** mirrors `drop_pg_instance.go` / `drop_s3_instance.go`: remove sidecar
     (if any) → `VervServicesService.Remove(DropRunningInstances: true)` →
     best-effort Docker network/volume cleanup → delete `secrets.Store` refs →
     `configResolver.Delete` + dependency cleanup.
4. **Secrets (`internal/service/secrets.Store`)**
   `SecretRef{Scope: "couchdb", Owner: <name>, Key: "admin_password"}` backed by
   `velez.secrets` in cluster mode. In single-node mode the container env/labels are
   read back (the `dockerPgInstances` pattern) — no new static map or JSON cache.
5. **Cluster satellite table (recommended over S3-style label-only)**
   `velez.couchdb_instances` mirroring `velez.registry_instances`:
   `service_id` PK/FK → `velez.services(id) ON DELETE CASCADE`, `admin_username`,
   `secret_ref`, `port`, timestamps. `List` joins it with `VervServicesService.List`
   so status/environment/image are never duplicated.
6. **Networking, config & address book**
   `ServiceConfigResolver.WriteEnv`/`WriteFile` for any rendered `local.ini` or env,
   `vervonomicon.BindEnvironmentNetwork` when `is_port_published=false`, and
   `AddressBook.Sync` / `Drop` so the instance's addresses stay registered.
7. **Owner binding & classification**
   Optional `owner_service` → `ServiceResources().UpsertResource(owner, instance, "couchdb")`,
   plus `LabelServiceCouchdb = "service-couchdb"` in `internal/domain/service_labels.go`.

### API & transport

New `api/grpc/couchdb_api.proto` (`CouchdbAPI`) + thin `internal/transport/couchdb_api_impl/`:

| RPC | HTTP | Notes |
|---|---|---|
| `CreateCouchdbInstance` | `POST /api/couchdb/create` | Validates name/port; enqueues `create_couchdb_instance`; returns `entity_id`, `action` |
| `ListCouchdbInstances` | `POST /api/couchdb/list` | Returns instances (no passwords) + `provisioning` tasks |
| `DropCouchdbInstance` | `POST /api/couchdb/drop` | Enqueues `drop_couchdb_instance` |
| `GetCouchdbInstanceCredentials` | `GET /api/couchdb/{name}/credentials` | **Only** RPC returning admin password, internal/external HTTP URLs, Fauxton URL |
| `ListCouchdbDatabases` | `POST /api/couchdb/database/list` | Lists user databases via the CouchDB HTTP API (`GET /_all_dbs`, excluding `_users`/`_replicator`/`_global_changes`) |
| `CreateCouchdbDatabase` | `POST /api/couchdb/database/create` | Creates a database (`PUT /{db}`); optional `owner_service` records a `velez.service_resources` binding |
| `DeleteCouchdbDatabase` | `POST /api/couchdb/database/delete` | Deletes a database (`DELETE /{db}`) and unbinds any owner resource |

### Frontend (`pkg/web/Velez-UI`)

- **List page** `/couchdb`: reuses `InstanceCount`, `ProvisioningRow`,
  `isInstanceProvisioning`, rounded table (`docs/product-rules/ui-pages.md`), and the
  `Create couchdb` primary action. Plus sidebar/router entries (`Routes.ts`,
  `Router.tsx`, `MainLayout.tsx`, `Sidebar.tsx`, `aasRoutes.ts`).
- **Create screen**: new `CouchdbScreen` registered in `CreateServiceDialog` and
  `serviceScreen.ts`, reusing `Input` + `validateInstanceName`, environment
  `Dropdown`, `BoxSelector`, `PortExposure`, optional owner-service `Dropdown`, and
  `TaskProgressScreen` for live step progress.
- **Service page `/service/:key`**: keeps the generic `ServiceInfoPage` (logs,
  metrics, env, `+ Deploy`, Stop/Restart) and adds a Drop branch in
  `ServiceLifecycleActions` + a `CouchdbConnectionSection` widget (mirroring
  `PgConnectionSection`: port mapping, masked admin password with reveal/copy,
  internal/external URLs, open-Fauxton link).

---

## 3. CouchDB product description (proposed v1)

### User problem

Today a user who wants CouchDB (for example the existing `obsidian-couchdb`
container in `infra-map` used for Obsidian LiveSync) runs a hand-maintained
`couchdb` container with ad-hoc env vars and volume names. It does not show up as a
managed database, has no guided credential handling, and has no first-class Drop.

### Target behavior

- **Create** from the CouchDB page or `Create service → CouchDB`:
  - `Name` (required; stored internally as `couchdb_<name>`, displayed bare)
  - `Environment` (defaults to the default environment)
  - `Box` (resource size, default `small`)
  - `Admin username` (defaults to `admin`)
  - `Port exposure` toggle + optional host port (container port `5984`; unpublished
    instances bind to the environment network and are reachable in-network)
  - `Owner service` (optional; records the `couchdb` resource binding)
  - `Isolation`: **Separate instance** (standalone single-node CouchDB; shared/clustered
    options are out of scope for v1)
- **Track progress** in the dialog via `TaskProgressScreen`
  (ensure secrets → resolve port → deploy → wait healthy → register row → bind owner).
- **Connect** from the row or the service page's Connection section:
  - Admin username + password (masked by default, reveal + copy)
  - Internal URL (`http://couchdb_<name>:5984`) and external URL (when published)
  - One-click link to CouchDB's built-in Fauxton admin UI (`/_utils`).
- **Manage databases** on the instance's Databases tab (mirroring S3's Buckets tab):
  - List user databases with document counts and disk size (CouchDB `GET /{db}` info).
  - Create a database (optional `owner_service` binding, recorded in `velez.service_resources`).
  - Delete a database behind a danger confirmation dialog.
  - Backed by a small internal CouchDB HTTP client (`internal/clients/couchdb`),
    reaching the container the same way `garage.AdminUrl` reaches Garage.
- **Onboard an existing CouchDB container** (mirroring `OnboardS3InstanceDialog`):
  - Unregistered `couchdb` containers appear as onboarding candidates
    (`ServicePattern` gains `SERVICE_PATTERN_COUCHDB`).
  - The onboarding dialog suggests an instance name and reads `COUCHDB_USER` /
    `COUCHDB_PASSWORD` from the container env when present; if the container was
    configured another way (e.g. `local.ini`), it prompts for the admin credentials
    and verifies them against `GET /_session`.
  - In single-node mode the user confirms recreation under Velez management while
    preserving the existing data volume and published ports; `register_container`
    gains a CouchDB branch that adopts the container, stores its admin secret, and
    upserts the instance row.
- **Operate** via the standard `/service/:key` page: logs, metrics, Stop/Restart,
  `+ Deploy` for image upgrades.
- **Drop** from `/service/:key` with a danger confirmation dialog explicitly warning
  that the container and its data volume are permanently deleted.

### Explicitly out of scope for v1

- Multi-node CouchDB clustering or automatic replication setup.
- Per-database non-admin user provisioning (`_security` members) and automatic
  injection of `COUCHDB_URL`/`COUCHDB_USER`/`COUCHDB_PASSWORD` into the owner
  service's environment (v1 records the resource binding only, matching PG).
- Data migration / backup orchestration beyond standard volume handling.

---

## 4. Decisions (locked with the user, 2026-12-16)

1. **Database CRUD is in v1.** Velez lists, creates, and deletes databases on an
   instance, with optional owner-service binding — mirroring S3's Buckets tab.
2. **Onboarding existing containers is in v1.** An existing CouchDB container in the
   user's remote setup (`ssh sc`) will be used as the manual onboarding acceptance
   target after local verification.
3. **Owner service = binding only.** Selecting an owner service writes a
   `velez.service_resources` row (`resource_type = "couchdb"`); no env vars are
   injected into the owner service.
4. **Pinned CouchDB 3.x image.** The builtin descriptor pins a specific CouchDB 3.x
   tag (exact patch verified against Docker Hub at implementation time); users
   upgrade deliberately via the existing `+ Deploy` flow.

## 5. Implementation slices & verification

1. **Backend lifecycle + API**: builtin `couchdb` descriptor, `couchdb_instances`
   migration + sqlc + `local_storage` container-derived backend, `CouchdbAPI` proto +
   `make codegen`, create/drop jobs, credentials, and `internal/clients/couchdb`.
2. **Database CRUD + onboarding**: database RPCs + Databases tab, `SERVICE_PATTERN_COUCHDB`
   discovery, `OnboardCouchdbInstanceDialog`, and the `register_container` CouchDB branch.
3. **Frontend instance flow**: `/couchdb` list page, `CouchdbScreen` create dialog,
   `CouchdbConnectionSection`, and Drop wiring in `ServiceLifecycleActions`.
4. **Verification**:
   - Unit tests alongside each layer (matching existing `*_test.go` conventions, real
     Docker/Postgres over new fakes).
   - Targeted e2e group (`make e2e-group GROUP=<name>`), never the full suite.
   - Manual onboarding check against the CouchDB container on `ssh sc` once local
     create/list/credentials/database/drop flows pass.
