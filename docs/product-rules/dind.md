# DinD (Docker-in-Docker) product rules

Canonical product rules for DinD as a service (`DindAPI`, `/dinds`, and the DinD
service page at `/service/:key`). Read alongside
[as-a-service.md](as-a-service.md) and [secrets.md](secrets.md).

## Socket modes: private vs exposed with mTLS

A DinD daemon has exactly two socket modes — never a mix of public plaintext and
private mTLS:

- **Private (default, backward compatible):** no Docker daemon port published on
  the host. `DOCKER_TLS_CERTDIR=""` and plaintext `tcp://<name>:2375` reachable
  only on the DinD's private Docker network `<name>-net`. Existing runners using
  `DOCKER_HOST=tcp://<name>:2375` without client certs keep working.
- **Exposed (mTLS):** the user opts into exporting the Docker socket and may
  optionally pick a host port; leaving it blank assigns a random free host port
  from Velez's port manager (never blocks Create). The UI reads the real bound
  host port back from the container's published `2375/tcp` port binding. `dockerd` runs with `--tlsverify` using Velez-issued certificates on
  TCP `2375`. The same mTLS applies to every TCP client of that daemon — private
  access on `<name>-net:2375` and public/host access via the published
  `<hostPort> -> 2375` mapping both require client certificates. No plaintext TCP
  socket is left listening alongside mTLS. Velez's own management connections
  continue to use `RuntimeResolver.NestedRuntime` (the `docker system dial-stdio`
  exec tunnel), which does not depend on TCP TLS.

Switching an existing DinD between private and exposed (or rotating daemon
certs) recreates the outer DinD container with the same `<name>-data` volume
(`/var/lib/docker`) and private network: inner containers and images survive on
the volume, with a short daemon downtime while the outer container restarts.
Enabling mTLS on a DinD that has plaintext TCP runners breaks those runners'
TCP connections unless they are switched to the issued client certs; the UI
states this consequence next to the confirmation.

## mTLS certificate authority and storage

- Velez generates and owns the PKI for an exposed DinD: a dedicated CA, a server
  certificate (SANs include `<name>`, `localhost`, `127.0.0.1`, and node
  addresses/requested DNS names), and a client certificate for the user. It
  does not rely on `docker:dind`'s auto-generated self-signed
  `DOCKER_TLS_CERTDIR` certificates.
- Private keys and certificates are stored exclusively through `secrets.Store`
  (scope per secret-store convention, owner = DinD name) — never in container
  env, labels, or ad-hoc files opened by feature code. Certificate PEM files are
  materialized onto a Docker volume mounted into the DinD container at deploy
  time so the daemon can start without Velez in the data path.
- The DinD service page has a dedicated **Certificate** section showing:
  - mode (`Private` vs `mTLS`), certificate status, expiry, and CA fingerprint;
  - `Issue certificate` (or `Enable mTLS` when private), `Rotate certificates`,
    and `Download client bundle` actions;
  - the downloaded bundle contains `ca.pem`, `cert.pem`, `key.pem` plus a short
    README/env snippet (`DOCKER_HOST=tcp://<host>:<port>`, `DOCKER_TLS_VERIFY=1`,
    `DOCKER_CERT_PATH`).
- **Old DinD without a certificate:** if a DinD was created before mTLS existed
  (or is still private with no certs in `secrets.Store`), the Certificate section
  shows a clear notice ("No mTLS certificate issued for this daemon") with a
  one-click `Issue certificate` action that runs the issue + enable flow
  (including the recreate confirmation above).

## Host port exposure for inner containers

By default **nothing is exposed** on the host for inner containers — the create
form and settings start with an empty port list, no default range.

Users manage a list of single TCP ports and port ranges (1:1 mapping: host port
= DinD container namespace port, TCP):

- An `Add port / range` button appends a single numeric port input row.
- Once the user enters a port number, a `Make a range` button appears to the
  right of the input. Clicking it turns the single input into two numeric inputs
  separated by `-` (from – to). The user can add multiple rows, mixing single
  ports and ranges.
- Rows that overlap each other are rejected inline before submit.
- **Availability check before proceeding:** before create (and before applying
  edits) Velez verifies every port in the list is free on the host — not already
  bound by a host Docker container and not claimed by another DinD's published
  mappings. Checking actual host occupancy (Docker `ListOccupiedPorts` / port
  bindings) is required; restricting choices to `Environment.AvailablePorts`
  (the dynamic port pool) is not required. Occupied ports block submission and
  are reported explicitly. Deploy-time bind conflicts remain a hard job error.
- Publishing a port on the DinD forwards host port `P` to port `P` inside the
  DinD network namespace; an inner container is reachable through it when it
  listens on / binds that port inside DinD (e.g. inner `docker run -p P:P`).

## Inner containers tab

The DinD service page is a dedicated DinD page (`DindServicePage`, selected via
`ServiceRouteDispatch` for DinD instances) with tabs:

- **Overview** — the standard service info/lifecycle content only. DinD's
  Certificate and Port exposure sections are never appended to Overview
  (decision 2026-12-28: Overview stays a single clean view).
- **Certificate** — a dedicated tab holding the Certificate section. Besides
  status/expiry/fingerprint and Issue/Rotate/Download actions, it offers
  one-click copy for the `DOCKER_HOST` endpoint (`tcp://<ip>:<port>`), the full
  env snippet, and each PEM (`ca.pem`, `cert.pem`, `key.pem`) from the client
  bundle, laid out as clean rows/blocks rather than plain text-on-text. Copy
  always goes through shared `copyText` (`processes/clipboard.ts`, with the
  textarea fallback for non-HTTPS origins — never bare `navigator.clipboard`)
  and reports failure via toast. The `Client certificates` heading sits above
  the certificates block; each PEM's `Copy` button (with `CopyIcon`) is placed
  at the top-right corner **inside** that PEM's code block.
- **Port exposure** — a dedicated tab holding `DindExposureSection` (socket
  exposure toggle and inner-container port/range editor).
- **Containers** — a separate tab listing containers running **inside** the DinD
  daemon (not outer Velez services): name, image, state/status, ports, and
  created time, via a `ListDindContainers` RPC implemented over
  `RuntimeResolver.NestedRuntime` (exec tunnel into the inner daemon). No extra
  network attachment or published port is required to populate this tab. It does
  not render a `N containers inside …` counter; loading shows skeleton rows and
  the `No containers inside this Docker daemon.` empty state is centered.

## DinD create & mTLS form behavior

- `Sysbox isolation` is checked by default ONLY when `GetSysboxStatus` reports
  `isRuntimeRegistered=true`. Without a registered `sysbox-runc` runtime the
  checkbox is unchecked, `disabled`, and an inline note explains that Sysbox is
  not installed (pointing to Settings → Sandbox).
- Revealing the mTLS socket host-port input (in Create DinD and Issue mTLS
  Certificate dialogs) and inline validation errors animates via the shared
  `AnimatedReveal` component (height + opacity, `AnimatePresence`, respects
  `prefers-reduced-motion`) — never an instant mount/unmount.
