# Kafka As-A-Service product rules

Shared AAS rules apply: [as-a-service.md](as-a-service.md).
Feature plan: `docs/plans/kafka_as_a_service.md`.

## Instance and default topology (confirmed with user 2027-01-01)

- A Kafka instance is a first-class Velez service named `kafka_<bare>` with
  container label `velez.kafka` (non-empty value), `VERV_SERVICE = kafka_<bare>`,
  `DisplayNameLabel = <bare>`, and `LabelServiceKafka = "service-kafka"`.
- **Default create makes ONE standalone Kafka broker in KRaft mode**
  (`process.roles=broker,controller`), with **no ZooKeeper**. Multi-node is
  opt-in later via **Add node**.
- Engine defaults: pinned `apache/kafka:3.9.1` image.
  - `CLUSTER_ID` is always explicitly generated (base64 URL UUID via
    `kafka-storage.sh random-uuid` or equivalent Go random generation) and
    persisted on container labels/instance metadata — never left to the
    image's shared default fallback `5L6g3nShT-eMCtK--X86sw`.
  - `KAFKA_LOG_DIRS=/var/lib/kafka/data` is set explicitly so logs live on the
    named data volume at `/var/lib/kafka/data` (image default
    `/tmp/kraft-combined-logs` would lose data on container recreation).
  - Listeners: internal broker listener `PLAINTEXT` on `9092` (also
    `inter.broker.listener.name=PLAINTEXT`), controller listener `CONTROLLER` on
    `9093` (`controller.listener.names=CONTROLLER`), and external client
    listener `EXTERNAL` on container port `9094` for published host access.
    `listener.security.protocol.map=PLAINTEXT:PLAINTEXT,CONTROLLER:PLAINTEXT,EXTERNAL:PLAINTEXT`.
  - Single-node `controller.quorum.voters` is `1@127.0.0.1:9093` (loopback self,
    always reachable by the controller itself). `offsets.topic.replication.factor`
    and transaction state log RF default to `1` on 1 broker and may be raised
    when more brokers join (topic create accepts `replication_factor`, default
    min(brokers, 3) or 1 — see plan).
  - Healthcheck via `kafka-broker-api-versions.sh` / TCP check on `9092`.
- `ListKafkaInstances` never carries secrets. `GetKafkaInstanceCredentials`
  returns internal bootstrap server(s), external bootstrap server (when port
  published), VPN/Tailscale endpoint when present, security protocol
  (`PLAINTEXT`), and cluster id. (v1 security protocol is PLAINTEXT; no password
  is minted — masked-secret UI applies to fields only when non-empty.)

## Multi-node as opt-in via Add node (confirmed with user 2027-01-01)

- **Add node** runs on an existing Kafka instance and creates a new Velez Kafka
  node (`kafka_<newBare>`) in the **same KRaft cluster**:
  - New node inherits the cluster's `CLUSTER_ID` (read from source instance
    metadata/labels, never freshly generated) and gets a unique integer
    `KAFKA_NODE_ID` (allocated above existing node ids, persisted in container
    label `velez.kafka.node-id` before deploy so task retries reuse it).
  - Default added role is **broker-only** (`KAFKA_PROCESS_ROLES=broker`): added
    brokers join the existing controller quorum via
    `KAFKA_CONTROLLER_QUORUM_VOTERS` pointing at an existing controller's
    **reachable** controller endpoint without modifying or restarting the
    existing controller quorum. Broker-only nodes do not expose `CONTROLLER`
    listener or `KAFKA_ADVERTISED_LISTENERS` controller entries.
  - `KAFKA_ADVERTISED_LISTENERS` must contain only addresses reachable by
    clients and peer brokers: for cross-machine links use explicit
    `advertised_host` (LAN IP, Tailscale/VCN IP, or published host) and the
    published host ports; for same-host local links the environment-network
    address may be used for `PLAINTEXT` and loopback/published host for
    `EXTERNAL`. Never advertise an unreachable container-internal address to
    external clients (that's why `EXTERNAL` listener exists).
  - A fresh node's storage formats automatically on first boot with
    `CLUSTER_ID` via the official image wrapper. Before joining an onboarded or
    re-used volume, Velez checks its stored `cluster.id` (from `meta.properties`)
    and fails with a clear user-facing error if it belongs to a different Kafka
    cluster — never silently reformats or corrupts data.
- Linking an already-existing Kafka container into Velez management goes through
  the standard full onboarding wizard first (Generic or `kafka` typed card).

## Topics, lifecycle, statelessness

- Typed sub-resources: **topic CRUD** (`ListKafkaTopics`, `CreateKafkaTopic`,
  `DeleteKafkaTopic`) via `kafka-topics.sh` executed inside a running cluster
  container (Docker exec, no new Go Kafka client dependency). Topic create
  accepts `partitions` (default 1) and `replication_factor` (validated
  `1..brokerCount`). Delete topic uses a danger confirmation dialog naming the
  topic and data loss.
- Drop lives only on `/service/:key` behind danger confirmation, runs as a
  durable job removing containers/sidecars (`DropRunningInstances: true`),
  best-effort volumes, `secrets.Store` refs if any, rendered config, and address
  book entries. Dropping one broker does not drop other brokers' volumes.
- Select containers by exact `VERV_SERVICE` and non-empty `velez.kafka` label,
  never Docker `name` substring matching. Group membership, node id, cluster id,
  and role are recovered from labels/metadata after a Velez restart — no
  process-memory state or new JSON files.
