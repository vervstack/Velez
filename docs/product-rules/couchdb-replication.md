# CouchDB replication product rules

Canonical rules for CouchDB-to-CouchDB continuous replication managed by Velez.
Shared AAS rules apply: [as-a-service.md](as-a-service.md), and credential
storage follows [secrets.md](secrets.md) (`secrets.Store` only).

## Model

- Replication uses **CouchDB's native `_replicator` database** on the target
  (continuous pull: target pulls from source). Velez never copies data files
  and never reimplements document replication itself.
- Replicator `source`/`target` are written in CouchDB 3.x endpoint-map form
  (`{"url": ..., "headers": {"Authorization": "Basic ..."}}`) with credential-free
  URLs and per-endpoint Basic auth headers. Reason: CouchDB's replicator passes
  URL userinfo passwords verbatim without percent-decoding, which breaks on
  generated passwords containing `/` or `+`; endpoint `headers` avoids that.
- Velez-managed replication documents in target `_replicator` have deterministic
  `_id`s prefixed `velez-mirror-` and are reconciled idempotently: unchanged
  documents are never rewritten, so periodic reconciles do not restart running
  continuous replication. Non-Velez `_replicator` documents are never touched.
- The replication definition (`source_url` without credentials, `source_username`,
  `replicate_security`, optional `databases` subset) is stored in a config document
  on the target CouchDB itself (database `velez_replication`, document `replication`).
  After a Velez restart Velez recovers every configured mirror from the target
  database — no in-memory or local-disk desired state.
- The source admin password is stored only in `secrets.Store` under its own
  non-container scope (`couchdb-replication-source`, never `couchdb` whose
  single-node backend returns container `COUCHDB_PASSWORD` and caches in memory).
  RPC list/status responses never return credentials or credentialed URLs.

## 'replicate security data too' toggle (confirmed with user 2026-12-26)

- Label: **replicate security data too**.
- Tooltip (exact): **when off - users and passwords won't be replicated. Without them you might not get access to replicated files**
- Default: **on** (`replicate_security` omitted/true in API).
- When **on**:
  - Continuous replication covers all non-system user databases on source plus
    the **`_users`** database (so CouchDB usernames and password hashes reach the
    target and users can authenticate there).
  - Velez continuously reconciles per-database **`_security`** ACL objects from
    source to target for replicated non-system databases (CouchDB native
    replication never copies `_security`). Source admin username/password are
    synced through the database replication; `_security` compare-and-put only
    writes target when it differs from source.
- When **off**:
  - Velez ensures empty system databases (`_users`, `_replicator`, `_global_changes`) exist
  on the target because CouchDB's replicator scheduler stalls without `_users`;
  creating the empty `_users` database copies no users or credentials.
- Velez does not create a `_users` replication document and stops/removes its
    previously created `velez-mirror-_users` replication document.
  - Velez does not sync `_security` objects to target.
  - Already-replicated user documents or permissions on target are **left in
    place** — turning the toggle off never wipes existing target data or users.
- Initial setup / updates validate connectivity and admin credentials against
  source from the target container's network vantage point and verify source and
  target are not the same CouchDB node (compared by `uuid` from `GET /`). Source
  credentials are validated before persisting to `secrets.Store`. A `source_url`
  must not embed `user:pass@` userinfo — credentials go in their own fields.
- Mirror source addresses should target a specific backend (e.g. direct CouchDB
  node or its fixed address), not rely on an unstable address that could resolve
  back to the target itself.
- Periodic background reconcile (in Velez, every ~30s) re-applies missing
  replication documents for new source databases (when no explicit subset is
  set), removes stale `velez-mirror-*` documents that no longer match the policy,
  and re-syncs `_security` when the toggle is on.

## API and UI surface

- RPCs on `CouchdbAPI`:
  - `SetupCouchdbReplication` (`POST /api/couchdb/replication/setup`) — validates,
    persists secret + config on target, creates/reconciles `_replicator` docs and
    initial `_security` sync synchronously.
  - `GetCouchdbReplicationStatus` (`POST /api/couchdb/replication/status`) —
    returns `configured`, credential-free `source_url`, `replicate_security`,
    per-database doc counts / replication state / `security_in_sync` and overall
    `in_sync`.
  - `DeleteCouchdbReplication` (`POST /api/couchdb/replication/delete`) — removes
    Velez-managed `velez-mirror-*` documents, target config document, and stored
    source password secret; leaves replicated databases and documents intact.
- UI: replication section on the CouchDB service page connection area
  (`CouchdbConnectionSection`) with status, Set up / Update dialog (containing the
  toggle and InfoMark tooltip above), and Stop replication behind a danger
  confirmation that states target data is kept.
