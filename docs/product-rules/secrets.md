# Secrets storage product & engineering decision

Status: confirmed decision (2026-12-24). Canonical rule for every new Velez feature
and service that handles credentials (API tokens, passwords, private keys,
registry credentials, DNS/DMS provider tokens).

## Standing decision (no per-product approval needed)

New products **must follow this rule without asking the product owner to choose
a secret-storage mechanism again**. A feature plan may reference this file
instead of re-opening the question.

## One interface for all callers

All product/feature secrets are read and written exclusively through
`secrets.Store` (`internal/service/secrets/store.go`: `Put`, `Get`, `Delete`,
`ListRefs`), addressed by `domain.SecretRef{Scope, Owner, Key}`.

- Nothing outside `internal/service/secrets` may access
  `storage.SecretsStorage` / the `velez.secrets` table directly.
- Feature code must not persist plaintext secrets in container env/labels,
  ad-hoc `local_storage` columns/files, or `local_state.Manager` JSON state.
  `local_state.Manager` is reserved for the Velez daemon's own identity and
  bootstrap state, not feature API tokens.

## Three backends behind the same interface

Callers never branch on deployment mode; the backend is selected in dependency
wiring (`internal/app`) and swapped by implementing the same `secrets.Store`
contract:

1. **Local file backend** — persistent secret file on a **mounted Velez volume**
   (restricted `0600` permissions, atomic writes, never ephemeral container-local
   disk or process memory) for single-node / dev mode and for secrets owned by
   **non-container** entities (such as DMS providers). Needed because today's
   single-node `dockerSecrets` stores secrets on Docker container env/labels,
   which breaks when the owner has no container. Because Velez's stateless hard
   rule otherwise bans on-disk files holding user-visible state, this backend is
   registered in `AGENTS.md` as an explicit deliberate exception alongside
   `local_state.Manager`: after a restart, every secret is read back from that
   mounted-volume file, and feature code may only reach it through
   `secrets.Store` (never by opening the file itself).
2. **Postgres backend** — `velez.secrets` table via
   `internal/storage/secrets/pg.go` (existing `dbStore` / `pgStorage` path).
3. **Svarog backend** — future external Vault-like secret service
   (`svarogStore`). Explicitly **not implemented now and not planned for the
   near future**. The `Store` interface and `SecretRef` model must remain
   compatible with plugging `svarogStore` in later purely by changing wiring.

## API and UI rules

- `List*` RPCs and list responses never include plaintext secret values — only
  non-secret metadata or `SecretRef` identifiers.
- Resolving a plaintext secret requires an explicit single credential/get RPC
  (or internal service-to-service lookup by `SecretRef`).
- In UI, secrets are masked by default with explicit Reveal and Copy actions
  (consistent with `as-a-service.md` §2.3).

## Concrete current-state gap found (2026-12-24 audit recon)

In single-node mode `dockerSecrets` (`internal/storage/local_storage/secrets.go`)
only persists `PgaasSecretScope` and `SecretScopeCouchdb` on container env/mounts;
**every other scope currently falls back to `secrets.NewStatic()` — an in-memory
map that loses secrets on Velez restart**. Routing durable non-container secret
scopes to the persistent mounted-volume file backend (instead of `NewStatic()`)
fixes this gap behind `secrets.Store` without changing any caller and never
breaks container-backed secret behavior.

## Cross-cutting audit follow-up

A dedicated roadmap task tracks migrating any legacy/ad-hoc secret storage paths
onto `secrets.Store` and implementing the persistent local-file backend so all
three supported consumption modes (local file now, Postgres now, Svarog later)
work uniformly across existing features.
