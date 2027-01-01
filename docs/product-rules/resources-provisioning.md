# `resources.yaml` deploy-time provisioning rules

Status: approved by user (2027-01-01). Applies to `CreateDeployFromVervonomicon`
in `internal/service/service_manager/verv_services/deploy_vervonomicon.go`.

## Scope and backward compatibility

- Auto-provisioning on deploy is implemented ONLY for `type: redis` and
  `type: clickhouse`.
- Other resource types (`postgres`, `local_volume`, `nginx`, …) keep the existing
  reconciliation/logging behavior: a `must_provision` entry of an unsupported type
  is logged and never blocks deploy or creates anything.
- `already_connected` entries are never re-created.

## Deterministic instance identity (statelessness)

- `UpsertResource` is a no-op in single-node `local_storage` mode, so `service_resources`
  rows alone cannot be used to recover the mapping between a `resources.yaml` entry
  and its AAS instance. Do not store the mapping only in process memory or a new JSON file.
- Instead derive a deterministic bare instance name from `(ownerServiceName, resource.Name)`:
  lowercase slug (characters outside `a-z0-9` become `-`, collapsed and trimmed of leading/trailing `-`),
  formatted as `<appSlug>-<resSlug>` with a deterministic `-<6 hex sha256>` suffix, truncated
  so the result matches `^[a-z0-9][a-z0-9_-]{1,31}$` (2..32 chars) with a non-empty start letter/digit.
  The same `(ownerServiceName, resource.Name)` always produces the same bare name.
- Target AAS service name is `<engine>_<bare>` (`redis_<bare>` or `clickhouse_<bare>`).
  An instance is considered present when root containers with exact label
  `VERV_SERVICE = <serviceName>` and non-empty engine instance label (`velez.redis` or the
  ClickHouse instance label) exist — never matched by Docker container `name` substring.

## Reconciliation outcomes

- Redis is `already_connected` (external) when `binds_to` has a non-placeholder host in
  Matreshka `data_sources` (existing `DataSourceHosts` rule). External `already_connected`
  resources get NO create call and NO Velez env injection.
- ClickHouse is `already_connected` (external) when an existing non-placeholder connection
  URL is already configured (`clickhouse_url` / `CLICKHOUSE_URL` in descriptor/app env).
  External `already_connected` resources get NO create call and NO Velez env injection.
- If the deterministic Velez AAS instance already exists, it is treated as `already_connected`
  (Velez-owned): skip create and go straight to connection resolution + env injection.
- Otherwise (`must_provision`, Velez-owned): provision via the real AAS create flow.

## Provisioning and readiness

- Call the AAS create path (or enqueue its `ActionCreate*` job via `jobsEngine.Enqueue`,
  which attaches to an already in-flight task) with:
  - `Name` = deterministic bare name, `Environment` = target deploy environment,
    `OwnerService` = owner app service name, `Box` from `resource.Box` when non-empty.
  - `IsPortPublished` default false (internal resources stay unpublished on the environment
    network; never expose DB ports publicly just because they came from `resources.yaml`).
  - ClickHouse `AdminUsername` defaults to `default`.
- Wait for the specific task to reach terminal status (`jobsEngine.WatchAfter` starting before
  the enqueued task's ID, or an equivalent exact-task-ID waiter — never accidentally return on
  an older DONE task) with a bounded per-resource timeout of 5 minutes.
- On task `FAILED`, timeout, or context cancellation, return a wrapped error from
  `CreateDeployFromVervonomicon` BEFORE calling `CreateNewDeploy`. Never deploy the app with
  a half-provisioned or failed new resource.
- On `DONE` (and on Velez-owned `already_connected`), verify the instance container exists and
  resolve its internal connection endpoint + credentials from AAS discovery/credentials
  (`secrets.Store` for passwords — never hardcoded or logged).

## Network and env injection

- Both the app container and provisioned resource must share `env.VervNetwork` (`verv` Docker
  network). AAS create binds resources via `vervonomicon.BindEnvironmentNetwork`; call
  `vervonomicon.BindEnvironmentNetwork(smerdRequest)` on the app request as well so internal
  service DNS aliases resolve from the app. Connection env uses the internal endpoint
  (service alias/host + container port on that network), NOT host `127.0.0.1` or published port.
- Inject connection env into `smerdRequest.Env` on EVERY deploy for Velez-owned instances
  (both newly provisioned and `already_connected`) so credentials/port changes propagate:
  - `redis`: `DATA-SOURCES_REDIS_HOST`, `DATA-SOURCES_REDIS_PORT` (decimal string),
    `DATA-SOURCES_REDIS_PWD` (non-empty generated password; also `DATA-SOURCES_REDIS_USER`
    when non-empty). Matreshka maps these to `data_sources` Redis (`host`, `port`, `pwd`).
  - `clickhouse`: `CLICKHOUSE_URL` (`http://<host>:<httpPort>`), `CLICKHOUSE_USER`,
    `CLICKHOUSE_PASSWORD` (Matreshka maps these to `environment.clickhouse_url`,
    `environment.clickhouse_user`, `environment.clickhouse_password`).
- Also call `ServiceResources().UpsertResource(ctx, ownerService, instanceServiceName, resourceType)`
  for cluster-mode graph/UI consistency. Because `local_storage` is a no-op there, deploy
  success must rely on deterministic naming + `smerdRequest.Env` persistence, not on
  `GetResources` finding the row. Ignore `already_connected` resource cleanup when a resource
  is removed from `resources.yaml` (do NOT auto-drop databases on descriptor removal).
- Secrets are never logged; env values are only placed into the container deployment spec.
