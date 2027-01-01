# ClickHouse As-A-Service product rules

Shared AAS rules apply: [as-a-service.md](as-a-service.md).
Feature plan: `docs/plans/clickhouse_as_a_service.md`.

## Instance and default topology (confirmed with user 2027-01-01)

- A ClickHouse instance is a first-class Velez service named `clickhouse_<bare>`
  with container label `velez.clickhouse` (non-empty value), `VERV_SERVICE =
  clickhouse_<bare>`, `DisplayNameLabel = <bare>`, and `LabelServiceClickhouse =
  "service-clickhouse"`.
- **Default create makes ONE standalone ClickHouse node** — never a multi-node
  cluster by default. Multi-node is opt-in later via **Add node**.
- Engine defaults: pinned `clickhouse/clickhouse-server:25.3` image, HTTP port
  `8123`, native TCP port `9000`, Keeper client port `9181` (internal by default),
  Keeper raft port `9234` (published/addressable only when members are not on the
  same Docker network), data volume at `/var/lib/clickhouse`,
  `restart: unless_stopped`, box default `medium` (1 GiB — `small` 512 MiB is below ClickHouse 25.3 + embedded Keeper idle RSS and OOM-kills queries), healthcheck via HTTP `/ping` or
  `clickhouse-client`.
- Admin username defaults to `default` (editable in wizard/onboarding), password
  generated or supplied at creation, stored in `secrets.Store` (`scope =
  "clickhouse"`), overlaid via `CLICKHOUSE_USER` / `CLICKHOUSE_PASSWORD` /
  `CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT=1` (never in descriptor YAML).
- `ListClickhouseInstances` never returns plaintext passwords. Only
  `GetClickhouseInstanceCredentials` returns them (masked in UI with
  Reveal/Copy), plus HTTP/native endpoints (internal, external, VPN if present)
  and the built-in HTTP web console/play URL (`/play`) link.

## Embedded ClickHouse Keeper (from day one)

- Every Velez ClickHouse node runs **ClickHouse Keeper embedded in the same
  container** (`keeper_server` in rendered config, client TCP port `9181`,
  client connections from the node itself via `127.0.0.1:9181`). A standalone
  node forms a 1-node Keeper raft, so adding replicas later never requires
  migrating away from non-coordinated storage.
- Keeper and cluster configuration lives in a rendered config file on the
  mounted config volume via `ServiceConfigResolver` (`config.d/velez.xml`),
  never edited by parsing container files and never held only in Velez memory.
  The config contains `keeper_server` (raft configuration for the group plus
  `<enable_reconfiguration>true</enable_reconfiguration>` — required because
  Keeper's `reconfig` is disabled by default), `zookeeper` (local
  `127.0.0.1:9181` plus other group Keeper endpoints so a new replica can
  connect to an existing Keeper immediately while its own Keeper joins),
  `remote_servers` (cluster definition named `default` so `ON CLUSTER default`
  works), and `macros` (`shard`, `replica`). Default database engine stays
  `Atomic` (do **not** set `default_database_engine=Replicated` without
  arguments — it breaks unqualified `CREATE DATABASE`).
- Adding a replica is **zero-restart for existing nodes** (verified on
  `clickhouse/clickhouse-server:25.3`):
  1. Update rendered config on existing members (`remote_servers`, `zookeeper`,
     `raft_configuration`) and run `SYSTEM RELOAD CONFIG` on them (verified to
     update `system.clusters` live without restart).
  2. Start the new replica container with its config (`raft_configuration`
     containing all group keepers, `zookeeper` listing existing reachable
     keepers plus loopback) and **leave it running — never restart it mid-join**.
  3. Run `reconfig ADD "server.<id>=<raftHost>:9234"` via
     `clickhouse keeper-client --host 127.0.0.1 --port 9181 -q ...` on the
     current Keeper leader (`flwc srvr` shows `Mode: leader`).
  4. Poll `SELECT 1` / HTTP `/ping` until the new replica is healthy. Do not
     issue a second `reconfig ADD` while one is still in progress (blocks
     leader for activity timeout).
- Data/DDL catch-up on a fresh replica (verified on 25.3): a brand-new replica
  does not auto-create local database objects by itself, so Velez runs on the
  new replica:
  - For each user database on source whose engine is `Replicated`: execute its
    `SHOW CREATE DATABASE` DDL (with `IF NOT EXISTS`, using the explicit
    3-argument form `Replicated('/clickhouse/databases/<db>', '{shard}',
    '{replica}')` — creating the same Replicated DB on the replica recreates
    its `ReplicatedMergeTree` tables and fetches all existing parts, verified).
  - For `Atomic` databases containing `ReplicatedMergeTree` tables: create the
    `Atomic` database on the replica and execute `SHOW CREATE TABLE` DDL of each
    `ReplicatedMergeTree` table verbatim (explicit zookeeper path preserved).
  - `Velez CreateClickhouseDatabase` for replicated databases uses
    `Replicated('/clickhouse/databases/<name>', '{shard}', '{replica}')` (with
    `ON CLUSTER` omitted and created per member of that shard by the job, so
    paths never cross shards).

## Multi-node as opt-in via Add node (confirmed with user 2027-01-01)

- **Add node** runs on an existing ClickHouse instance and creates a new Velez
  ClickHouse node (`clickhouse_<newBare>`) connected to it. User picks role:
  - **Replica (default):** joins the same shard as the target/source node as an
    additional replica. Velez expands Keeper raft membership (persisted keeper
    node id per member), updates `remote_servers` and raft config on all group
    members, rolling-restarts members safely (waiting healthy between restarts),
    and brings up the new replica. Replicated tables replicate data to the new
    replica; existing replicated tables/databases are provisioned on the new
    replica so replication starts without manual SQL.
  - **Shard:** adds a new shard to `remote_servers` (`<default>` cluster) so
    `Distributed` tables can shard workload across shards. Each shard can have
    multiple replicas via `Add node` with role Replica on a node of that shard.
- **Reachability:** cross-machine members use reachable addresses (published
  host ports on a reachable host IP, Tailscale/VCN address, or explicit
  user-supplied host/port overrides) for Keeper raft peer hostnames and
  `remote_servers` replica hosts. Same-host members on the same environment
  network may use internal network addresses. Never advertise an address only
  routable from the local container itself (such as `127.0.0.1` to peers).
- **External/pre-existing nodes:** a pre-existing container is linked by
  onboarding it through the standard full onboarding wizard first; manual
  external endpoints are used as reachable connection endpoints and are never
  mutated via out-of-band container file edits.

## Lifecycle, sub-resources, statelessness

- Typed sub-resources: **database CRUD** (`ListClickhouseDatabases`,
  `CreateClickhouseDatabase`, `DeleteClickhouseDatabase`) via ClickHouse's HTTP
  API with admin credentials from `secrets.Store`, never by parsing files.
  Delete database uses a danger confirmation dialog naming the database and
  data loss. Optional `owner_service` on create records a
  `velez.service_resources` binding (`resource_type = "clickhouse"`).
- `ListClickhouseInstances` returns instances with bare display name,
  environment, HTTP port, admin user, cluster/shard summary, creation date,
  plus `provisioning` tasks (in-flight rows filtered from normal rows).
- Drop lives only on `/service/:key` behind danger confirmation, runs as a
  durable job removing containers/sidecars (`DropRunningInstances: true`),
  best-effort volumes, all `secrets.Store` refs, rendered config, and address
  book entries. Dropping one replica does not drop other replicas' data.
- Select containers by exact `VERV_SERVICE` and non-empty `velez.clickhouse`
  label, never Docker `name` substring matching. Recover all state after Velez
  restart from Postgres/container labels/config and `secrets.Store`.
