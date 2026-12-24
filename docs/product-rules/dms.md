# DMS (Domain Management Service) product rules

Status: confirmed product decisions (2026-12-24). Feature scope and the
explicitly approved AAS-contract cuts live in
[../plans/dms_as_a_service.md](../plans/dms_as_a_service.md).

## Product shape

- DMS manages domains and DNS records at external DNS providers. It is a
  **service in Velez without a bootstrapped Docker container** — a service does
  not have to be containerized (the VCN external-provider model is precedent).
- DMS gets **its own AAS-style list page** (own sidebar entry/route, bare instance
  names without internal prefixes, create flow with async task progress, no Drop
  button in the list — per `ui-pages.md`) and the **standard Velez service page**
  (`/service/:key`), adapted to a non-container instance (credentials,
  provider/zones/keys and DNS tabs instead of container-only tabs/actions).
- DMS registers as a Velez service instance so it is visible in the service
  inventory and has a stable service key, but never calls container bootstrap,
  image pull, port publishing, or container provisioning for itself.

## Multi-engine architecture

- DMS is built for **multiple DMS/DNS engines**. Cloudflare is the first engine,
  not a hardcoded assumption in core DMS logic.
- Core DMS talks to a common **engine interface and registry** (engine type key
  such as `cloudflare`, capability methods such as `ValidateToken` /
  `ListZones` / `ListRecords` / `CreateRecord` / `UpdateRecord` /
  `DeleteRecord`). Provider-specific HTTP details live in the Cloudflare client
  and engine adapter only (`internal/clients/cloudflare` + engine adapter).
- Core DMS code must not import Cloudflare-specific API types.

## Create dialog and engine lifecycle

- The create DMS dialog is **provider-driven**: token field label, placeholder,
  validation/hint text, required token permissions, and provider help links come
  from the selected engine's descriptor and change when the user switches the
  engine (Cloudflare descriptor shown first; future engines plug in their own).
- **An initial provider API token is required to create a DMS instance** — there
  is no purpose in creating an empty DMS without credentials. The dialog blocks
  creation without a token and passes it to `AddDmsToken` right after instance
  creation; if token validation/storage then fails, the UI tells the user the
  instance exists and lets them open it to add a valid key.
- **The engine is immutable after creation.** It is chosen once in the create
  dialog, cannot be edited on the DMS service page, and no update API may change
  an existing instance's engine. Using another provider means creating a new DMS
  instance.
- Token entry forms (create dialog and Add Token form) follow the mandatory
  external-credential Ping rule in [secrets.md](secrets.md): a **Ping token**
  button checks the token via `PingDmsToken` (non-persisting, returns accessible
  zones) and `AddToken` still re-validates with the provider before storing.
- The create dialog (and later the Add Token form) must show the exact token
  policies the user needs at the provider. For Cloudflare:
  **Zone → Zone → Read** and **Zone → DNS → Edit**, with Zone Resources scoped to
  the zone(s) the user wants DMS to manage.

## DMS service page layout and tables

- Instance header shows the **provider icon** next to the instance name; the
  engine subtitle sits directly below the name on the **exact same left vertical
  edge** (`margin: 0`, `align-items: flex-start` on the title column) with clear
  spacing between title and subtitle.
- Tab label font size equals table column header (`th`) font size (`1rem`, with
  `font-family: inherit` on buttons).
- Keys table shows **Token** (masked preview; revealed secret inline on request)
  and **Created** columns — token labels are **removed completely** (domain model,
  API, UI; proto field numbers/names reserved in `DmsTokenMeta` and
  `AddDmsToken.Request`). Tokens are distinguished by masked suffix and creation
  date.
- **No unapproved additions (hard rule, product-wide):** never add fields,
  metadata (like token labels), tabs, buttons, endpoints, or behaviors that are
  not explicitly approved by the product owner and recorded in product rules.
  Propose first, get explicit approval, record the decision here, and only then
  implement. The `Assign domain` tab, RPC, and `AssignRecord` engine method were
  removed under this rule (domain-to-IP mapping is ordinary `A` record CRUD in
  Zones & DNS via the record dialog).
- Keys and DNS record tables follow the mandatory table rules in
  [ui-pages.md](ui-pages.md) via the shared `SimpleTable` component: top-right `+`
  opens `AddDmsTokenDialog` (with `Ping token`) or `DmsRecordDialog` (used for both
  create and edit); row actions live in `ThreeDotMenu` and Delete confirms via
  `ConfirmDialog`. DMS tables never render inline add/edit forms below the table.

## Tokens, zones, and secrets

- DMS supports **multiple API tokens** with a **many-to-many relation between
  tokens and zones/domains**: one user can add several Cloudflare tokens, and
  each token may grant access to a different subset of zones (a single account
  token or zone-scoped token per domain).
- DMS provider API tokens are stored **only via `secrets.Store`** following
  [secrets.md](secrets.md) — never in plaintext in DB domain rows, container
  env/labels, or `local_state` files. `List*` RPCs return masked metadata/ref only.

## MVP user behavior (slice 1)

1. Create/list/drop a DMS instance for an engine (Cloudflare first); drop cleans
   up Velez instance state and `secrets.Store` refs. External DNS records already
   created at the provider are **kept by default** on drop (never silently delete
   live customer DNS; record deletion is an explicit separate action).
2. Add / list (masked) / delete provider API tokens; validate token with the
   provider on add and fetch its accessible DNS zones.
3. View zones/domains and their DNS records; CRUD DNS records (A, AAAA, CNAME)
   from DMS with explicit destructive confirmation on delete.
4. Pointing domains at nodes/services is done **manually via DMS API/UI DNS
   record CRUD** (A-record dialog) for M2. Per-service domain assignment in
   Vervonomicon and "Assign domain" on AAS components is **deferred** to the
   separate next roadmap (`5a6b3a67-3a95-42a1-90c1-1dc9cf84fb65`); the standalone
   DMS Assign-domain UI stays removed.

## ACME DNS-01 via certbot + Velez CronJob (approved 2026-12-24)

- Issuance and renewal run in a **`certbot/certbot` container** launched by the
  existing Velez **`CronJob`** engine (`cronjobs.Service` → `Executor.Run`), NOT
  an in-Velez ACME library. Cron definitions persist in `cron-jobs.json` on the
  mounted state volume (single-node) or Postgres `velez.cron_jobs` (cluster).
- Renewal runs on a daily cron schedule with `certbot certonly --manual
  --preferred-challenges dns --keep-until-expiring --cert-name <primaryDomain>`
  so certbot reuses one lineage per domain (no `-0001` lineage split / stale
  `ssl_certificate` paths) and only renews near expiry. `OnSuccess` reloads nginx
  (`nginx -s reload` via `CronExec`), same as HTTP-01.
- Certs live in the existing `<ws>-acme` named volume (`subpath: conf` →
  `/etc/letsencrypt`), attached read-only to nginx and read-write to the certbot
  cron container, so `/etc/letsencrypt/live/<certName>/...` symlinks resolve.
- `--manual-auth-hook` / `--manual-cleanup-hook` scripts run inside the ephemeral
  certbot container and call a **dedicated scoped Velez DMS challenge HTTP
  endpoint** — never Cloudflare directly — so any DMS engine works.
- Hook auth: a random per-job token (never master `VelezKey`) written to a
  root-readable `0600` file on the mounted ACME volume and passed to hooks by
  file path; plaintext is **never** in `CronJob.Env` (which is persisted in
  `cron-jobs.json` / Postgres job payload) and never logged. Velez persists only
  the token's SHA-256 hash in a non-secret `CronJob.Env` entry (so lookup survives
  restart and deleting the cron job immediately revokes access) and compares
  hashes constant-time. The endpoint restricts callers to TXT
  `_acme-challenge.<domain>` records on `_acme-challenge` names within the job's
  allowed domain list, resolving the zone and its owning token via
  `dms.Service` and writing through `Engine` (`proxied: false`, `ttl: 120`).
  TXT is a supported DMS record type alongside A/AAAA/CNAME.
- Trigger is **API-only** (`EnableAcmeDnsCerts` RPC + grpc-gateway REST route);
  **no new UI buttons/tabs** are added in this slice.
