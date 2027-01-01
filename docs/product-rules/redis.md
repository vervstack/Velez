# Redis As-A-Service product rules

Shared AAS rules apply: [as-a-service.md](as-a-service.md).
Feature plan: `docs/plans/redis_as_a_service.md`.

## Instance and default topology (confirmed with user 2027-01-01)

- A Redis instance is a first-class Velez service named `redis_<bare>` with
  container label `velez.redis` (non-empty value), `VERV_SERVICE = redis_<bare>`,
  `DisplayNameLabel = <bare>`, and `LabelServiceRedis = "service-redis"`.
- **Default create makes ONE standalone Redis master** (never a replica, never
  a multi-node deployment by default).
- Engine defaults: pinned `redis:7.4` (or `redis:7.4-alpine`) image, container
  port `6379`, data volume at `/data` with AOF enabled (`appendonly yes`),
  `restart: unless_stopped`, box default `small`, healthcheck via `redis-cli ping`.
- Admin password is generated at creation (or supplied on onboarding), stored in
  `secrets.Store` (`scope = "redis"`), and applied via `requirepass` and
  `masterauth`. The same password authenticates reads, writes, and replica sync.
- `ListRedisInstances` never returns plaintext passwords. Only
  `GetRedisInstanceCredentials` resolves the password (masked by default in UI
  with Reveal/Copy).
- Typed sub-resource CRUD is **explicitly cut** (user-approved §2.4 cut):
  Redis logical databases `0..15` are fixed, so no database/bucket CRUD tab is
  built. Topology/replication status is shown instead.

## Multi-node as opt-in via Add node (confirmed with user 2027-01-01)

- Multi-node is **optional** and added after creation through **Add node** on an
  existing Redis instance (service page Connection/Topology section), never
  forced by the create wizard. Create wizard creates one standalone node.
- **Add node** creates a new Velez Redis node (`redis_<newBare>`) connected to the
  target master:
  - New node runs as a replica (`replicaof <masterAddr> <masterPort>`,
    `masterauth`) of the current master.
  - Source master may be a local Velez Redis service, a Velez Redis service on
    another machine (via its reachable host/Tailscale endpoint), or a reachable
    endpoint. Nodes must use **reachable** addresses (`host:port` that peers can
    actually dial — published host port on a reachable host IP or Tailscale/VCN
    address for cross-machine links, environment-network address for same-host
    links). Internal-only container IPs are never advertised for cross-machine
    links.
  - `replica-announce-ip` / `replica-announce-port` (or explicit config) ensures
    the master and Sentinels see a reachable replica address, not `127.0.0.1`.
- **Sentinel automatic failover:** once a group has at least one replica
  (>=2 Redis nodes), every node in the group runs a Sentinel companion container
  (`redis-sentinel` from the same Redis image) sharing the node's network
  namespace (`network_mode: container:<rootId>`, labels `VERV_SERVICE` and
  `Sidecar="true"`), following the S3 WebUI sidecar pattern so redeploy and Drop
  handle it. Sentinel publishes its client port via the root container's port
  bindings (`26379` container port).
  - Sentinel quorum defaults to the majority of configured Sentinels (`N/2 + 1`).
  - UI notes that 3 nodes give real 1-node-failure tolerance (2-node quorum
    cannot elect a leader when one node is down).
- **Live master resolution:** `GetRedisInstanceCredentials` resolves the current
  master from a reachable Sentinel (`SENTINEL get-master-addr-by-name`) when
  Sentinels are configured, falling back to the configured master endpoint when
  running standalone. It returns internal, published external, and (when present)
  VPN endpoints, replica endpoints, and Sentinel endpoints. Passwords are never
  in URLs.
- **Statelessness:** group membership, role (`master`/`replica`), group name, and
  master reference are derived from container labels and config on the Docker
  objects (`velez.redis.group`, `velez.redis.role`), never from process memory or
  new JSON files. Secrets live only in `secrets.Store` (or container env readback
  for container scope). After a Velez restart all instance and topology facts
  recover from Docker/Postgres + `secrets.Store`.
- **Selection and cleanup:** select containers by exact `VERV_SERVICE` and
  non-empty `velez.redis` label, never Docker's substring `name` filter.
  Drop is only from `/service/:key` behind a danger confirmation dialog, runs as
  a durable job removing sidecars (including Sentinel companions, via
  `VervServicesService.Remove` with `DropRunningInstances: true`), containers,
  volumes, `secrets.Store` refs, rendered configs, and address-book entries.
  Dropping a replica does not delete its master's data.
