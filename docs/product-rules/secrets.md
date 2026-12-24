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

## External credential connectivity check (Ping) — required everywhere

For **every external system** configured via credentials (DNS/DMS provider
tokens, registry logins, S3/cloud keys, database credentials, API keys, etc.):

1. **Validate before persisting.** Saving credentials must first check them
   against the external provider/system from the backend; invalid or
   unreachable credentials are rejected and never written to `secrets.Store`.
2. **Explicit Ping action in UI.** Every credential-entry form (create dialog,
   add-key form, settings tab) provides a visible **Ping / Check connection**
   button that calls a **non-persisting** validate RPC and shows the outcome
   (success with useful scope info such as accessible zones, or the provider's
   error) before the user saves.
3. **Ping never saves or logs plaintext.** Ping RPCs only verify and return
   non-secret metadata; they never write to `secrets.Store`/DB and never include
   the token in error text or logs.

## API and UI rules

- `List*` RPCs and list responses never include plaintext secret values — only
  non-secret metadata or `SecretRef` identifiers.
- Resolving a plaintext secret requires an explicit single credential/get RPC
  (or internal service-to-service lookup by `SecretRef`).
- In UI, secrets are masked by default with explicit Reveal and Copy actions
  (consistent with `as-a-service.md` §2.3).

## Current backend state (audited 2026-12-24)

In single-node mode `dockerSecrets` (`internal/storage/local_storage/secrets.go`)
keeps container-owned secrets on container env/mounts and routes non-container
scopes to the persistent file backend (`NewFile` at `secrets.json` alongside
`local_state_path`, `0600` + atomic writes) when `localStatePath` is set. The
stateless exception for this file is registered in `AGENTS.md`. Postgres mode
uses `pg.go` (`velez.secrets`) for all scopes. Feature callers (`dms`, `couchdbaas`,
`pgaas`, jobs) depend on `secrets.Store`; `internal/app` and `ServiceManager.Secrets()`
are the DI swap point for a future `svarogStore`.

## Cross-cutting audit follow-up

A dedicated roadmap task tracks migrating any legacy/ad-hoc secret storage paths
onto `secrets.Store` and implementing the persistent local-file backend so all
three supported consumption modes (local file now, Postgres now, Svarog later)
work uniformly across existing features.
