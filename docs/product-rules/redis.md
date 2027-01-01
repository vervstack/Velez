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
  (>=2 Redis nodes), every node in the group gets a Sentinel container
  (`redis-sentinel` from the same Redis image) running in its **own independent
  network namespace** on the same environment Docker network — verified on real
  Docker 2027-01-01: a Sentinel sharing the master's netns loses its network when
  the master stops and cannot run failover. With independent Sentinels 2 of 2
  reached quorum and promoted the replica in ~8s preserving data.
  - Sentinel containers carry `VERV_SERVICE = <nodeServiceName>` (so group
    cleanup via `VervServicesService.Remove` removes them and Drop cleans them),
    `RedisSentinelLabel` (non-empty group name), `RedisSentinelForLabel` (owner
    Redis node service name), and `RedisGroupLabel` — and do **not** set
    `RedisInstanceLabel` or `Sidecar="true"` (so they never appear as separate
    Redis instances or get treated as netns-sharing sidecars).
  - Sentinel config uses `sentinel monitor velez-master <masterReachableHost> 6379
    <quorum>` (never `127.0.0.1` unless master is on this loopback — peers must
    monitor the same reachable master address), `sentinel auth-pass velez-master
    <password>`, top-level `requirepass <password>` (client/Sentinel auth; NOT
    `masterauth` — `masterauth` is a redis-server directive, verified pitfall),
    `sentinel down-after-milliseconds velez-master 5000`,
    `sentinel failover-timeout velez-master 20000`, `sentinel parallel-syncs
    velez-master 1`, `sentinel resolve-hostnames yes`. Sentinels auto-discover
    peers via the master's `__sentinel__:hello` pub/sub channel — there is no
    `SENTINEL MEET` command (`SENTINEL MEET` returned unknown subcommand in lab;
    `CLUSTER MEET` is Redis Cluster only).
  - Redis nodes use `--replica-announce-ip <ownReachableIP>` (and
    `--replica-announce-port` for cross-machine published links) so replicas and
    promoted masters are never advertised as `127.0.0.1`.
  - Sentinel quorum defaults to `N/2 + 1` of configured Sentinels; with 2
    Sentinels and quorum 2 both Sentinels survive a Redis master container stop.
    UI notes 3 nodes tolerate a full host failure.
  - Sentinel publishes its own container `26379` port on a host port when peers
    are cross-machine (its own network namespace has its own port bindings).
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
