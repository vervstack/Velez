# As-A-Service (AAS) domain — product & engineering contract

Status: canonical reference for designing, reviewing, and implementing any
`*AsAService` capability in Velez (Postgres, S3/Garage, Container Registry,
CouchDB, Runners, HAProxy, WebServers, DinD, and future engines).

Read this before planning or building a new AAS service. It defines the shared
product behavior users expect and the existing building blocks an implementation
must reuse. Feature-specific scope lives in `docs/plans/<service>_as_a_service.md`.

---

## 1. Product definition

An **AAS instance** is a managed instance of a specific engine — a database,
object store, registry, CI runner, proxy — that Velez provisions, configures,
and operates on the user's behalf.

Two product rules define the domain:

1. **An AAS instance is a first-class Velez service underneath.** It gets the
   same `velez.services`, `deployment_specifications`, and `deployments` records,
   goes through the ordinary `VervServicesService.CreateNewDeploy` → deploy
   watcher → `create_smerd` path, and is operated from `/service/:key` (logs,
   metrics, Stop/Restart, `+ Deploy`, VCN/Proxy). **There is never a parallel
   container provisioner.**
2. **An AAS instance is more than a raw container to the user.** It has a
   dedicated list page and create wizard, generated and guarded admin
   credentials, engine-aware defaults (ports, volumes, healthcheck), typed
   sub-resources (databases, buckets, keys), and a safe Drop flow.

---

## 2. Mandatory product surface

Every new AAS feature ships the parts below. If one does not apply to a specific
engine, the feature plan must say so explicitly and the user must approve the cut.

### 2.1 Dedicated list page (`/<engine>`)

- Sidebar entry, route (`Routes.ts`, `Router.tsx`, `MainLayout.tsx`), and
  post-drop return mapping (`aasRoutes.ts`).
- Primary toolbar action: `Create <engine>` (per [ui-pages.md](ui-pages.md)).
  **No Drop action in the list** — Drop lives on `/service/:key`.
- Rounded table (`border-radius: var(--radius)`) showing the bare display name
  (never the internal `pgaas_`/`s3_`/`cr_`/`couchdb_` prefix), environment,
  engine-specific summary (port, admin user, database, etc.), creation date,
  and a link to `/service/:key`.
- **Provisioning state:** in-flight creates/drops render as `ProvisioningRow`
  fed by `List...Response.provisioning`; an instance whose create task is still
  running is filtered out of the normal rows (`isInstanceProvisioning`).
- **Empty state:** explains the engine's purpose and offers the primary create
  button. Loading and query-error states use the shared UI primitives.

### 2.2 Guided creation (`CreateServiceDialog`)

- Product card in `CreateServiceDialog`'s `PickerScreen` plus a direct entry
  point (`initialScreen`) from the list page.
- Standard fields (reuse existing widgets, do not rebuild them):
  - **Name** — required, validated inline (`validateInstanceName`).
  - **Environment** — defaults to the default environment.
  - **Box** — resource size via `BoxSelector` (default `small`).
  - **Port exposure** — `PortExposure` toggle + optional host port; unpublished
    instances must remain reachable inside the environment network.
  - **Owner service (optional)** — records a `velez.service_resources` binding
    (`resource_type = "<engine>"`). This surfaces the dependency in the service
    graph and Resources tab. Injecting env vars into the owner service is a
    separate, explicit product decision — never assumed.
  - Engine-specific options (e.g. admin username, optional Web UI sidecar,
    external storage backend).
- **Async progress:** submission enqueues a job and immediately swaps the form
  to `TaskProgressScreen` (`TasksApi.WatchTask(name, action)`), showing per-step
  status, human-readable port/validation errors, and Back/Close controls.

### 2.3 Connection & credentials

- `/service/:key` renders a Connection section with port mapping, **internal
  endpoint** (reachable by services in the same environment network), **external
  endpoint** (when published), and a link to the engine's built-in web console
  when one exists (e.g. CouchDB Fauxton `/_utils`).
- Passwords/tokens are **masked by default**, with explicit Reveal and Copy
  actions.
- `List...` responses **never** carry plaintext secrets. Exactly one
  `Get...Credentials` RPC resolves the stored secret reference.

### 2.4 Typed sub-resources (when the engine has them)

- Engines with natural sub-resources (S3 buckets/keys, CouchDB databases) manage
  them from a dedicated tab/section using the engine's native API — not by
  parsing container files.
- Destructive sub-resource actions (delete database/bucket) use a danger
  confirmation dialog naming the resource and the data loss.

### 2.5 Drop & cleanup

- Drop is triggered from `ServiceLifecycleActions` on `/service/:key` behind a
  danger confirmation dialog stating that the data volume is permanently deleted.
- Drop runs as a durable job in this order:
  1. Remove sidecars sharing the network namespace.
  2. `VervServicesService.Remove` with `DropRunningInstances: true`.
  3. Best-effort removal of dedicated Docker networks and volumes (log and
     continue on failure, ignore not-found).
  4. Delete all `secrets.Store` refs for the instance.
  5. Delete rendered config (`ServiceConfigResolver.Delete`) and service
     dependencies/addresses.

### 2.6 Onboarding existing containers

- Onboarding is part of the default AAS scope; cutting it requires the same
  explicit user approval as any other §2 surface. Cover it with automated tests
  as well as a live check.
- Unregistered containers running the engine's image appear as onboarding
  candidates (`OnboardingCandidate.suggested_pattern`).
  - Candidates appear both on the service's list page
    (`<AvailableOnboardings serviceType="..."/>`) and on the general Services
    page (`<AvailableOnboardings/>`). The default filter in
    `AvailableOnboardings.tsx` must not exclude the new `serviceType`; only
    service-specific placements such as S3/Garage are excluded there.
- Candidate discovery and the Onboard action target the image-bearing workload
  container itself, never a sidecar or the network-namespace group as a proxy.
  A CouchDB container that has sidecars sharing its network namespace (for
  example a Tailscale sidecar with `network_mode: container:<couchdb>`) remains
  an individual onboarding candidate with its own Onboard action.
  - Both `AvailableOnboardings` rows and `/services` container cards (including
    cards inside a shared-network `NetworkGroup` under "Show all containers")
    highlight the sidecars sharing that container's network namespace. A
    sidecar card shows which host container it shares network with instead of a
    competing Onboard button.
  - `NetworkGroup` does not render a single group-header Onboard button and
    does not hide the candidate's per-card Onboard button.
  - Clicking Onboard for any container on `/services` (a container card or an
    unscoped `<AvailableOnboardings/>` row) always opens the full multi-step
    onboarding wizard (`openOnboardDialog`: Containers → Type → Review →
    Vervonomicon target-YAML preview → progress). It never starts registration
    directly and never replaces the wizard with a short single-purpose form.
    Scoped `<AvailableOnboardings serviceType="..."/>` widgets on the Headscale
    and S3 pages keep their specialized flows.
  - Sidecars are onboarded together with the workload container by the
    existing `registerContainer` network-group handling (sidecar adoption and
    namespace re-attachment); they are highlighted in the UI, not offered as
    separate standalone candidates.
  - The wizard always opens on step 1 (**Containers**, `initialStepIndex: 0`)
    and `context.containers` includes both the clicked container and its
    sidecars (`sidecarContainersFor` from `useOnboardingNetworkLookup`), so the
    user can review/pick network root and service roles before choosing a type.
  - A well-known image with a known `suggestedPattern` (e.g. CouchDB) is
    **autoselected** on the Type step (`initialOnboardContext.screen`), not only
    hinted at; the user can still pick another type.
  - Service type availability is driven by the container marked **Service**
    (`serviceIdOf(roles)`), never by the network root / originally clicked host
    container. The host (network root) can be any group member (for example a
    Tailscale sidecar). Changing only the network root never forces `generic`.
  - On the Type step the selectable options are **Generic** (always) plus the
    adoptable pattern matching the **service container's** `suggestedPattern`
    (when the roles were changed away from the original container, only
    `couchdb` and `postgres` typed patterns are supported alongside Generic).
    All other pattern cards are disabled: a card matching another container in
    `context.containers` (the pack scan) is disabled with tooltip "This type is
    available if you switch service container to `<name>`" and a **Switch**
    button that sets that container as the service role and navigates back to
    step 1 (Containers). The tooltip icon and Switch button render inside the
    card (overlaid at its bottom-right, not in a row below it). Cards with no
    matching container in the pack are simply disabled with no extra tooltip.
    Well-known service container ⇒ only its type and Generic are
    selectable (e.g. CouchDB ⇒ `generic` + `couchdb`, never registry/runner/pg).
  - Review renders the adopt form (image, credentials from env, bind mounts)
    from the **service container** (`serviceContainerOf(context)`), keyed by
    service container id so switching service resets form drafts. The
    `RegisterContainer.Request.container_id` stays the originally requested
    container (`originalRootId`); role changes travel in `root_container_id` /
    `service_container_id`. On single-node role changes: ports render as ONE
    merged table (deduped root + service ports) with per-row Export toggle and
    Host new input; `ports` are published by the network root
    (`replace_root_ports: true` replaces the root's PortBindings, empty ports
    unpublish all, because all containers share one network namespace). Volumes
    render one table per member (Root and Service, headed `Volumes — <name>`),
    each `bind_mount_links` entry tagged with `container_id` (empty = service
    container, keeping untagged calls backward compatible). Converting a bind to
    a named volume creates a bind-backed named volume on that member's source
    path and rewrites that member's `Binds` on recreation. Cluster-mode role
    changes still edit service links only and keep ports unchanged.
  - Backend role changes (`root_container_id` / `service_container_id` set) allow
    `generic`, `couchdb` and `postgres` patterns, image/tag overrides and member
    bind links (kept or linked to named volumes); `runner`/`registry` patterns
    remain unsupported on role changes, and port overrides on cluster-mode role
    changes remain rejected. Single-node service-member recreation
    (`recreateSidecarsJob` / `switchRootJob`) stamps
    `registeredLabels(serviceName, pattern)` and applies the service image
    override on the service member.
  - Vervonomicon diff blocks (`OnboardDiffBlocks`) mark fields that single-node
    recreation preserves by cloning the container spec (`Entrypoint`, `User`,
    `WorkingDir`, `HostConfig` fields and kept host binds where Create named
    volume is false) with the non-red
    `ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE` status and custom hint
    `"Supported by default container runtime"`, instead of red `UNSUPPORTED`.
    Only truly unrepresented settings stay `UNSUPPORTED`.
    Only truly unrepresented settings stay `UNSUPPORTED`. A port left out of
    `published` because the user toggled Export off gets the dedicated status
    `ONBOARD_PREVIEW_STATUS_NOT_EXPORTED` (amber warning triangle with tooltip
    "You disabled port export — this port will not be published on the host"),
    never red UNSUPPORTED and never counted as an onboarding risk.
  - Finish confirmation renders centered in an overlay covering the wizard and
    `OnboardConfirm` is ONE combined card (risk, root-switch and restart notes
    together) whose confirm button calls `onConfirm` once directly — never
    chures `ConfirmDialog` chained steps, because chures `ConfirmDialog` invokes
    `onClose` after `onConfirm` and its unpositioned wrapper collapses inside a
    flex dialog body.
- Review-step layout and controls for adoptable patterns:
  - `Image` and `Version` are editable free-form text inputs (`image_name` and
    `image_tag` on `RegisterContainer.Request`, carried as `target_image` on
    the task payload so `inspect_container` does not overwrite them) and are
    sent only when changed from the current repo/tag. Live substring search of
    local vs external registry tags is tracked separately in Trello #173
    (`https://trello.com/c/nhSYDi13`).
  - Bind mounts render as a clean table: **Container path | Host path | Create
    named volume**. Direct host binding is the default (`isKeptAsBind: true`).
    Enabling "Create named volume" reveals an editable volume-name field
    prefilled with `defaultLinkVolumeName`. System paths (`.sock`, `/dev`, …)
    stay binds with the checkbox disabled. Volume links omit `volumeName` when
    `isKeptAsBind` is true.
  - Ports render as a compact table: **Container port | Host now | Export |
    Host new** with fixed-width inputs and no per-row warning prose. Turning
    `Export` off omits that port from `req.Ports` (`ports: []` unpublishes all).
    Port availability checks must send auth (`checkPortAvailability` passes
    `GetInitReq()`); a missing auth header surfaces as HTTP 403 and a false
    "Unable to check port availability" error. The container's own current
    occupied port is accepted via `isCurrentPort`.
- In the wizard, CouchDB is an adoptable product type (`couchdb`, suggested
  from `SERVICE_PATTERN_COUCHDB`). Its Review step offers the same port and
  bind-mount link choices (`bind_mount_links`) as other adoptable types and
  prefills the admin username/password inputs from `COUCHDB_USER`/
  `COUCHDB_PASSWORD` in container env (`initialCouchdbUsername` /
  `initialCouchdbPassword`); blank fields still fall back to env on the backend.
  Credential and service-name text inputs are width-bounded (`max-width: 26rem`).
- CouchDB registration through the wizard submits the `couchdb` pattern with
  `serviceName = couchdb_<instanceName>`, explicit `bindMountLinks`, and the
  `previewToken` from `PreviewRegisterContainer`. The backend verifies admin
  credentials against the live CouchDB API before recreating anything and
  stores the exact previewed vervonomicon descriptor (`previewToken` snapshot)
  rather than rebuilding a different one after the fact.

---

## 3. Engineering blueprint — what to reuse

Do not build new infrastructure for any of the items below.

### Backend

| Concern | Reuse | Reference implementation |
|---|---|---|
| Container shape | Builtin vervonomicon descriptor under `internal/service/service_manager/vervonomicon/builtin/<engine>/` (`builtin.go` `go:embed`). **Shape only** — image, port, volume, healthcheck, box. **No credentials in YAML.** | `builtin/postgres/`, `builtin/garage/` |
| Deploy request | `builtin.Read` → `vervonomicon.MergeEnvironment` → `SourceKindBuiltin` → box/volume/port overlay → `NewBoxResolver(boxes).ResolveRequest` → overlay name, env/config, labels → `CreateNewDeploy` | `pgaas/pgdeploy/descriptor.go`, `jobs/create_s3_instance.go` (`resolveS3Descriptor`) |
| Create / Drop orchestration | Durable `TaskHandler` (`Action`, `NewContext`, `BuildJobs`) registered in `internal/app/custom.go`; `EnqueueReplacing(ctx, name, action, payload)` | `internal/jobs/create_pg_instance.go`, `drop_pg_instance.go`, `drop_s3_instance.go` |
| Task payloads | Flat proto messages in `api/grpc/tasks.proto`. **No `oneof` fields** (`encoding/json` cannot round-trip them — see `docs/jobs_engine.md`). Secrets go to `secrets.Store`, never into regenerated task state. | `CreateS3InstanceTaskPayload`, `ensureSecret` |
| Port allocation | Node port manager (`deployPortHolds` + `PortReservationId`); persist resolved host ports in the task payload so resumed tasks reuse them | `resolveS3PortsJob` |
| Deploy wait | `recordDeployBaseline` + `waitForCreateSmerd` + `SmerdEntityID(env, serviceName)` | `waitForPgDeployJob` |
| Secrets | `internal/service/secrets.Store` (`Put`/`Get`/`Delete`/`ListRefs`) keyed by `domain.SecretRef{Scope, Owner, Key}`. Nothing outside `secrets` touches `velez.secrets`. | `pgSecretRef`, `domain.S3AdminTokenSecretRef` |
| Instance metadata | Cluster: satellite table keyed by `service_id` FK → `velez.services(id) ON DELETE CASCADE`, joined with `VervServicesService.List` for live status/env/image. Single-node: container labels + env/ports via `local_storage` (with at most a short-lived pending overlay). | `velez.pg_instances`, `velez.registry_instances`, `local_storage/pg_instances.go` |
| Naming & labels | `<engine>_` prefix on the internal service name; `VERV_SERVICE` = full name; `DisplayNameLabel` = bare name; engine marker label (`velez.<engine>`); derived `LabelService<Engine>` in `service_labels.go` | `internal/domain/labels/verv_labels.go`, `service_labels.go` |
| Config & addresses | `ServiceConfigResolver.WriteFile`/`WriteEnv`, `BindEnvironmentNetwork` for unpublished ports, `AddressBook.Sync` on create / `Drop` on delete | `create_s3_instance.go`, `drop_s3_instance.go` |
| Engine admin API | Small typed HTTP client under `internal/clients/<engine>`; resolve the container's reachable URL from the container runtime | `internal/clients/garage` (`AdminUrl`) |
| Transport | `<engine>_api.proto` + thin `internal/transport/<engine>_api_impl/`; `Create`/`Drop` return `entity_id` + `action`; `Get...Credentials` is the sole secret-returning RPC | `api/grpc/pgaas_api.proto`, `internal/transport/pgaas_api_impl/` |

### Frontend (`pkg/web/Velez-UI`)

- **List page:** copy the structure of `pages/postgres/PostgresPage.tsx` or
  `pages/s3/S3Page.tsx` — `InstanceCount`, `ProvisioningRow`, `isInstanceProvisioning`,
  rounded CSS-module table.
- **Create wizard:** add a `<Engine>Screen` next to `PostgresScreen`/`S3Screen`,
  reusing `Input`, `Dropdown`, `BoxSelector`, `PortExposure`, `Choice`, and
  `TaskProgressScreen`. Register it in `serviceScreen.ts` (`PRODUCT_CARDS`,
  `SCREEN_TITLES`) and `CreateServiceDialog.tsx`.
- **Service detail:** add a Connection/credentials widget (modeled on
  `PgConnectionSection` + `PgInstanceCredentials`), a `ServiceLifecycleActions`
  Drop branch, and an `aasRoutes.ts` entry.
- **Onboarding:** mirror `OnboardS3InstanceDialog` and `openOnboardDialog`.

---

## 4. Hard invariants (every AAS must satisfy)

1. **Stateless Velez:** after a Velez restart, every visible fact about an
   instance is read back from Postgres (cluster) or from the Docker container's
   labels/env/config/volumes (single-node). No new static maps, mutex caches,
   or JSON state files. See `AGENTS.md` → "Velez is stateless — hard rule".
2. **Exact label selection:** select an instance's containers by its exact
   `VERV_SERVICE` label, never by Docker's substring `name` filter. See
   `docs/known_pitfalls.md`.
3. **No caller mutation:** never normalize request fields in place through
   caller-owned pointers.
4. **Backward compatibility:** existing AAS protos, routes, and local-storage
   behaviors keep working; new request options are additive/optional.
5. **Code style:** separate `err = ...` from `if err != nil`; assign struct
   literals to named variables before passing them to functions.

---

## 5. Definition of done for a new AAS

- [ ] Product plan in `docs/plans/<service>_as_a_service.md` with locked user decisions.
- [ ] Builtin descriptor + create/drop jobs + satellite storage (cluster & single-node).
- [ ] Proto API + credentials RPC + database/resource CRUD (if applicable) + `make codegen`.
- [ ] Onboarding flow (default scope; cutting it needs explicit approval) verified against a real pre-existing container and covered by automated tests.
- [ ] List page (`/<engine>`) with empty, loading, and error states.
- [ ] Create wizard screen in `CreateServiceDialog` with task progress.
- [ ] Hero icon assigned in `serviceHeroIcons.tsx` (`AAS_HERO_ICONS` + `SERVICE_LABEL_HERO_ICONS` for the engine's `LabelService*`, plus the matching `PRODUCT_CARDS` icon). Every `LabelService*` constant in `internal/domain/service_labels.go` must have an entry — `serviceHeroIcons.test.ts` enforces this in `.githooks/pre-commit`.
- [ ] Provisioning rows (`ProvisioningRow`) fed by `List...Response.provisioning`.
- [ ] Connection & credentials section on `/service/:key` (masked secrets, internal/external/VPN endpoints).
- [ ] Drop action on `/service/:key` with danger confirmation and full cleanup job.
- [ ] Unit/package tests alongside changed layers (real Docker/Postgres where required
      by `AGENTS.md`; unique names + `t.Parallel()` for Docker-global resources).
- [ ] Scoped e2e group run (`make e2e-group GROUP=<name>`), `make lint`, frontend
      tests/build, and documented manual verification steps.

---

## 6. Pre-merge verification checklist

**Container discovery & identity**

- [ ] Select containers by exact `VERV_SERVICE` and `velez.<engine>=true` labels;
      never use Docker's substring `name` filter or assume the container name is
      the service name. Onboarded containers retain their original Docker name
      (`couchdbaas/service.go`, `newInstanceClient`).
- [ ] Do not use an empty marker value (`{"velez.<engine>": ""}`): Docker treats
      it as "label absent" and matches zero marked containers.

**Onboarding & recreation**

- [ ] A Tailscale sidecar becoming the network root (`switch_root`, `network_mode` owner)
      is a supported target topology for any service, never rejected by role rules.
      Because switching restarts `tailscaled` and forces a fresh login to its login
      server, `switch_root` with a Tailscale new root must:
      - pre-flight reachability of the login server (`<login-server>/key`, parsed from
        `TS_EXTRA_ARGS --login-server` with the Tailscale default fallback) from inside
        the candidate container (via `ExecInspectedContainer`, which does not require
        Velez ownership labels) before `releaseOriginal` stops or moves anything; on
        unreachable control plane the job fails with a clear user-facing error and all
        original containers keep running under their original IDs;
      - gate completion after new root + members start and BEFORE
        `SetSwitchedServiceContainerId` (the `Rollback` commit point) and
        `dropSwitchBackups`: Tailscale new root reports `tailscale status --json`
        `BackendState == "Running"` with a non-empty `TailscaleIPs` list (read via
        `ExecInspectedContainer`, not label-gated `Exec`) and the service member
        container is running. On timeout/failure the job returns an error without
        setting `SwitchedServiceContainerId` so the worker's Rollback restores the
        original containers and backups are preserved;
      - apply this pre-flight + gate to every Tailscale new root (fresh and old):
        freshly created Tailscale containers have no cached session and also require
        `/key` reachability at first boot. Freshly created sidecars created directly
        by VCN bootstrap already fail their own `isTailnetHealthy` check, but a root
        switch must never leave a half-logged-out `ts` namespace committed.
- [ ] On the wizard Containers step (`OnboardContainersScreen` / `RootChangeWarning`),
      switching an existing running Tailscale sidecar to network root shows an explicit
      warning (in addition to the generic root-change warning) that switching restarts
      the Tailscale tunnel, temporarily takes its Tailscale IP offline, and disrupts
      services/clients that reach workloads via that Tailscale IP until `tailscaled`
      re-authenticates (and that the workload's namespace becomes dependent on the
      sidecar staying online).
- [ ] `verify_pg_login` verifies Postgres credentials via `psql` executed inside the
      candidate container (`ExecInspectedContainer` against the container's own
      interface IP, never `127.0.0.1` loopback which stock Postgres `pg_hba.conf`
      marks `trust`), not by TCP from Velez's process: unpublished candidates with
      no shared Docker network (e.g. Velez via `make serve-sc` from a workstation)
      have no `ContainerAddress` route before recreation. Non-zero psql exit fails
      with `ErrPgLoginFailed` before recreation runs.
- [ ] Verify the candidate appears on both the Services page and the service's
      list page, and the Services-page button opens the full multi-step
      onboarding wizard (`openOnboardDialog`, starting on step 1 Containers with
      sidecars listed and ending in the Vervonomicon `targetYaml` preview), never
      a direct-start shortcut. Well-known `suggestedPattern` images arrive with
      Type already autoselected, and a changed Image/Version shows up in
      `targetYaml` and the recreated container. Port availability requests
      return 200 (not 403) and keeping port 5984 on CouchDB reports no false
      availability error; turning `Export` off unpublishes that port.
- [ ] Onboard a real running container with both a named data volume and a
      published host port; verify its pre-existing data survives recreation.
- [ ] Verify the published port survives and check `exposedPort` and `externalUrl`
      after onboarding. `applyRegisterOverrides` clears all ports when
      `KeepPortMapping` is false and `req.Ports` is empty
      (`internal/jobs/register_container_links.go`).
- [ ] Payload ↔ job-graph contract rule: every onboarding path enqueuing
      `RegisterContainerAction` must build a `RegisterContainerTaskPayload`
      that satisfies the preconditions of the exact job chain `BuildJobs`
      selects for it, in single-node mode as well as cluster mode. Never
      reject, strip, or omit a request field (such as `bind_mount_links`,
      `ports`, or `preview_token`) in a transport branch when the selected job
      chain still validates or consumes that field downstream — conversely, a
      custom transport branch must run on a matching custom job chain
      (`BuildJobs` dispatch). Any bespoke AAS branch that bypasses standard
      `RegisterContainer` wiring requires a test that runs the selected job
      preconditions on a real-shaped container inspect with bind mounts and
      published ports (not only pure-helper unit tests with mocked dialogs).
- [ ] Onboard a container with **host bind mounts** in single-node mode (either
      linked to named volumes backed by the same host path or kept as binds via
      `is_kept_as_bind`) and confirm `inspect_container` passes, the data in the
      host directories survives recreation, and the recreated mounts match the
      Vervonomicon preview. Also repeat with a sidecar sharing its network
      namespace.
- [ ] Verify attached networks and recreate-sensitive settings live. Recreation
      only re-attaches the environment network plus descriptor `extra_networks`;
      arbitrary pre-existing Docker networks (custom networks, aliases, static IPs),
      shared `NetworkMode`, restart policies, and resource limits are not automatically
      preserved by `RegisterContainer`. Preserve them or explicitly surface or reject
      them in the onboarding dialog rather than silently dropping them.
- [ ] State whether sidecar-paired containers (`rootContainerId` /
      `serviceContainerId`) can be onboarded or are rejected, and whether the
      generic `OnboardDiffScreen` preview/diff supports that pattern.

**Sidecars, VCN & proxy**

- [ ] Verify `/service/:key` → **VCN** (`TailscaleSidecarDialog` →
      `ConnectService` → `PrepareVervonomiconVcnSync`) attaches a
      `tailscale/tailscale` sidecar sharing the engine's network namespace, and
      redeploy recreates it (`recreateSidecarsJob`).
- [ ] Check whether `Get...Credentials` returns the VPN/Makosh endpoint or only
      internal and published external URLs; document any gap.
- [ ] For HTTP engine inbound load-balancing, use HAProxy with an HTTP check
      (`docs/product-rules/haproxy.md`); `ServiceProxyButton` only sets outbound
      `HTTPS_PROXY` on the service container.
- [ ] Verify Drop removes sidecar state volumes (e.g. `<service>-ts-sidecar`)
      as well as the engine data volume. `VervServicesService.Remove` drops
      containers carrying `VERV_SERVICE`, including sidecars.

**Stateless recovery & readiness**

- [ ] Restart Velez after both a fresh create and onboarding; verify credentials
      and instance listing recover from Postgres or container env/labels without
      an in-memory cache.
- [ ] Poll the engine's health endpoint (e.g. CouchDB `/_up`, Postgres
      `pg_isready`) before live API assertions or dependent steps; Docker
      `running` alone does not mean the engine is ready.

**Toolchain & repo hygiene**

- [ ] Install the exact `protoc-gen-go` version in `tools/codegen-versions.txt`
      before `make codegen` to avoid generated `.pb.go` version drift.
- [ ] Run `golangci-lint run --fix` on touched packages before committing; the
      pre-commit hook enforces full-repo `golangci-lint` (including `wsl_v5`
      whitespace rules) and all non-e2e Go tests.

---

## 7. Reference implementations

| Engine | Plan / feature doc | Notable extras |
|---|---|---|
| Postgres | `docs/features/pgaas_and_registry_plugin.md`, `docs/plans/pg_replication_failover.md` | Satellite table, replication, HAProxy balancer integration |
| S3 / Garage | `api/grpc/s3_api.proto`, `internal/service/service_manager/s3aas/` | No satellite table (label/config-derived), buckets & keys, Garage layout bootstrap, WebUI sidecar, onboarding |
| Container Registry | `docs/features/pgaas_and_registry_plugin.md` §4 | `copy_to_volume` htpasswd, optional UI sidecar, S3-backed blob storage |
| CouchDB | `docs/plans/couchdb_as_a_service.md`, `docs/product-rules/couchdb-replication.md` | Database CRUD, Fauxton console link, onboarding, continuous pull replication with `_security`/`_users` toggle; VCN via service page; VPN URL in credentials RPC; Drop cleans up Tailscale state volume |
| Grafana / Loki / VictoriaMetrics / Tempo + Grafana plugin & Alloy | `docs/plans/grafana_observability_as_a_service.md`, `docs/product-rules/observability.md` | Label-derived instances (no satellite table), Grafana wizard stack companions + datasource/dashboard provisioning, plugin in single-node & cluster, Alloy log/metrics/traces collection with scrape policy hot reload, `metrics`/`otel_port` signal gates. Approved cuts: §2.4 sub-resource CRUD UI and §2.6 onboarding for all four. |
