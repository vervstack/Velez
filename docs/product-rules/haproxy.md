# HAProxy product rules

Canonical rules for HAProxy-as-a-Service (`HaproxyAPI`, `/haproxy` pages).
Shared AAS rules still apply: [as-a-service.md](as-a-service.md).

## Instance model and source of truth

- One HAProxy AAS surface (`/haproxy`, `HaproxyAPI`, service name `haproxy_<name>`)
  supports multiple backend engines. PostgreSQL is the default and existing
  PostgreSQL instances, wizard flow, and `haproxy.cfg` output stay unchanged.
- Source of truth is the `velez.haproxy` label, the mounted config volume
  (`haproxy_<name>-config`), and labels/config metadata on it — no satellite
  instance table. Engine kind is carried in `velez.haproxy-engine` label and
  `HaproxyInstance.engine` RPC field; absent label / default enum means
  PostgreSQL (backward compatible).
- Drop is only on `/service/:key` (per `ui-pages.md`), removes config volume and
  port reservation as today.

## CouchDB backends (confirmed with user 2026-12-25)

- Create wizard offers engine choice `PostgreSQL` (default) vs `CouchDB`.
  For CouchDB:
  - Container listener port defaults to `5984` (PostgreSQL uses `5432`). Host
    port publishing follows the same `publish_port` / `port` rules as PG; `5984`
    host port is NOT forced when occupied.
  - Listener uses `mode http` (frontend and backend) — not `mode tcp` — with
    `option httpchk GET /_up` and `http-check expect status 200`. CouchDB `/_up`
    returns 200 without auth, so CouchDB configs never embed credentials or
    `option pgsql-check`.
  - Timeouts accommodate CouchDB long-polling (`_changes`) and large
    attachments: `timeout connect 5s`, `timeout http-request 30s`,
    `timeout client 300s`, `timeout server 300s`.
  - Backend source is either a Velez CouchDB service on the same node
    (`velez.couchdb` label / `couchdb_` service) OR a manual endpoint via
    `HaproxyConnectionTarget` (Docker network, public endpoint, Tailscale
    endpoint) — manual/remote endpoints are first-class because HAProxy on one
    server (e.g. `rf`) commonly fronts CouchDB on another (e.g. `sc`). VCN
    sidecar (`sidecar_container_id` / `BootstrapVcnSidecar`) is reused as-is.
  - Backend validation checks HTTP `GET /_up` (HTTP 200) through the selected
    connection target — never the PostgreSQL probe container.
- Roles: all three existing roles are supported for CouchDB — `PRIMARY`
  (active), `BACKUP` (`backup` server flag), and `BALANCED` (renders
  `balance roundrobin`). Active + Backup is the recommended setup for
  migration; UI labels them Active / Backup / Balanced.

## Switching active backend (`SelectHaproxyMaster`)

- For CouchDB, switching active backend is **traffic-only**: Velez rewrites
  `haproxy.cfg`, runs `haproxy -c` check, atomically installs config, and sends
  `SIGUSR2` graceful reload. Velez NEVER stops, starts, pauses writes on, or
  replicates any CouchDB instance during a switch.
- Switching works by backend name for any backend in the instance's configured
  list — both Velez-service backends and manual endpoint backends — and MUST
  NOT require the previously active backend to be running or healthy (the
  operator may intentionally stop the source CouchDB during migration).
- Switching re-renders from the stored full backend list so Backup/Balanced
  peers are never dropped from the config (unlike PG's legacy
  `replaceHaproxyPrimary` single-server replacement). The selected backend
  becomes the non-backup active server; when roles were Backup-based, remaining
  non-selected backends stay `backup` (preserving them for subsequent
  failback). Full backend descriptors are persisted alongside `haproxy.cfg` in
  the config volume so re-render is lossless across restarts.
- UI label for CouchDB switch action: "Switch active backend", with explicit
  hint that it only redirects HAProxy traffic and that data must already be
  replicated to the target.
- Freezing writes during migration is a deliberate manual operator action using
  the existing Velez service Stop action (or pausing the writer service), not
  an implicit side effect of HAProxy switching.
