# DMS (Domain Management Service) — MVP slice 1 plan

Status: approved for implementation (product decisions confirmed 2026-12-24).
Product rules: `docs/product-rules/dms.md`, `docs/product-rules/secrets.md`.
AAS contract baseline: `docs/product-rules/as-a-service.md`.

## Product behavior in slice 1

DMS is a **non-containerized service** in Velez managing external DNS providers
through pluggable engines (Cloudflare first, multi-engine by contract).

1. List page `/dms` with its own sidebar entry and `Create DMS` flow (Cloudflare
   engine selected, instance name validated, token entered) — shows bare names,
   empty state, and in-flight provisioning rows per `ui-pages.md` / AAS §2.1.
2. Standard service URL `/service/:key` opens the DMS service detail view via
   label dispatch (`ServiceRouteDispatch.tsx`), without container-only actions
   (no Stop/Restart/`+ Deploy`, no container terminal/logs dependency).
3. Credentials / Keys tab: add, list (masked), and delete Cloudflare API tokens;
   on add, validate token via Cloudflare API and discover accessible zones.
   Plaintext resolution only via a dedicated credentials RPC (masked UI default
   with Reveal/Copy, AAS §2.3).
4. Zones & DNS tab: list zones/domains accessible to the instance's tokens; list
   DNS records of a zone (A, AAAA, CNAME focus); create/update/delete records
   with a danger confirmation on delete.
5. Assign domain to node/service: create or update an `A` record `<name>.<zone>`
   pointing to a chosen Velez node's public IP through the token bound to that
   zone. Optional handoff to existing WebServer `CreateWebServerSite` /
   `EnableAcmeCerts` HTTP-01 flow is supported where a WebServer is selected,
   but DNS-01 ACME is **out of scope** for slice 1.
6. Drop on the DMS service detail view: danger confirmation dialog stating that
   external DNS records at the provider are **kept**, and Velez's instance
   record, bindings, and `secrets.Store` refs are removed.

## Explicit user-approved cuts to the AAS §2 container contract

User explicitly approved these cuts for non-container services (2026-12-24):

- **No container bootstrap** (§1.1, §2.2): no Docker image pull, container
  create, `CreateNewDeploy` deployment record, or `deploy_watcher` involvement.
- **§2.2 fields cut:** `BoxSelector` and `PortExposure` do not apply (no
  container ports/boxes). Standard Name and Environment fields are kept where
  applicable. Async job submission → `TaskProgressScreen` **is kept**.
- **§2.5 Drop differs:** Drop does not call `VervServicesService.Remove` or
  delete Docker networks/volumes; it deletes DMS bindings, `secrets.Store`
  refs, and the non-container service record via a durable job. External DNS
  records are preserved.
- **§2.6 Onboarding existing containers: N/A** — DMS manages external APIs, not
  pre-existing engine containers.
- **Kept:** own list page, bare display names, `/service/:key` service detail,
  masked credentials + single credentials RPC, typed sub-resource tabs (tokens,
  zones, DNS records) driven by the engine's API, durable async create/drop.

## Multi-engine contract

- `internal/service/dms` owns core orchestration and depends only on an `Engine`
  interface (e.g. `ValidateToken(ctx, token) ([]Zone, error)`,
  `ListRecords(ctx, token, zoneID)`, `CreateRecord`, `UpdateRecord`,
  `DeleteRecord`, plus zone listing) and an engine registry keyed by engine
  type (`cloudflare` registered by default; new engines register without
  changing core callers).
- Cloudflare API v4 HTTP client lives in `internal/clients/cloudflare` (plain
  `net/http` + `Authorization: Bearer <token>`, following `internal/clients/garage`
  and `registryclients` conventions — no heavy SDK).
- Cloudflare-specific JSON/API structs stay inside `internal/clients/cloudflare`
  and the Cloudflare engine adapter; `internal/service/dms` uses domain types
  (`domain.DmsTokenMeta`, `domain.DmsZone`, `domain.DnsRecord`).

## Persistence and secrets

- **Tokens (plaintext secret values):** exclusively via `secrets.Store`
  (`internal/service/secrets/store.go`) with a DMS `SecretRef` scope. Fix the
  single-node `dockerSecrets` fallback so non-container scopes persist to a
  file-backed `storage.SecretsStorage` on the mounted `local_state_path` volume
  (`0600`, atomic write) instead of the current in-memory `secrets.NewStatic()`
  fallback (`internal/storage/local_storage/secrets.go:72-85`). Postgres mode
  continues using `pg.go` (`velez.secrets`). Never touch that file directly
  outside `internal/storage/secrets`.
- **Bindings / non-secret metadata & non-container service records:**
  - Cluster mode: persist via existing storage abstractions / Postgres tables
    (or `velez.services` row with no deployment records, since `GetService` and
    `GetServiceMetrics` already handle `len(smerds) == 0` — verified in
    `internal/service/service_manager/verv_services/get.go` and `metrics.go`).
  - Single-node (`local_storage`): `dockerServices` (`services.go`) currently
    derives `List`/`GetByName` from Docker containers and loses `upserted` on
    restart. Persist non-container service metadata and DMS bindings in small
    JSON records on the **mounted `local_state_path` volume** — precedent:
    `internal/storage/local_storage/vervonomicons.go` and `cronjobs/disk.go` —
    and merge them into service `GetByName`/`List` lookups (or resolve them in
    the DMS-backed service query layer) so they survive Velez restart.

## Non-container service page & lifecycle buttons

- Add a DMS service label (e.g. `service-dms`, following `verv_labels.go`
  conventions) and map it in
  `pkg/web/Velez-UI/src/pages/service/ServiceRouteDispatch.tsx` (`LABEL_PAGES`)
  to the DMS service detail page (so both `/service/:key` and links from `/dms`
  land on the right view).
- DMS detail page omits container lifecycle actions (`Stop`, `Restart`,
  `+ Deploy` from `ServiceLifecycleActions.tsx`) and shows DMS tabs + a custom
  `Drop` action backed by the DMS drop job.

## Proto, jobs, and transport

- Read `docs/jobs_engine.md` **before** writing `TaskHandler` scaffolds.
- Non-container durable jobs follow `internal/jobs/create_service.go`
  (`createServiceHandler`: `validate_name` → `upsert_service`, no Docker calls).
  Create/Drop DMS instances use `TaskHandler` (`Action`, `NewContext`,
  `BuildJobs`) with proto `TaskContext` payloads and `NamedJob` steps, enqueued
  via `jobsEngine.Enqueue` and watched via `Watch` (pattern:
  `internal/transport/vcn_api_impl/service_connect.go:68-91`).
- Define `api/grpc/dms_api.proto` with `google.api.http` annotations (`/api/dms/...`),
  run `make codegen` with exact versions from `tools/codegen-versions.txt`,
  implement thin transport in `internal/transport/dms_api_impl/impl.go`
  registering both gRPC server and grpc-gateway handler (pattern:
  `internal/transport/s3_api_impl/impl.go`), and wire into `internal/app`.

## Testing & style gates

- Follow `AGENTS.md` code style strictly: error assignment and check on separate
  lines; struct literals assigned to a named variable before passing to calls.
- Never break backward compatibility; never mutate caller-owned structs in place.
- No hand-written fake storage/client implementations replacing real storage or
  API clients. Cloudflare HTTP client tests run the real `net/http` client against
  `httptest.Server` verifying URLs, Bearer header, JSON bodies, and error mapping.
  Secret storage tests run real file/Postgres backends in temp dirs and verify
  persistence across new store instances (restart simulation).
- Targeted Go tests (`go test` on touched packages with local `GOCACHE` if needed)
  and UI build (`cd pkg/web/Velez-UI && bun install && bun run build`) must pass.
