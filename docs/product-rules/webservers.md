# WebServers reverse proxy & subdomain proxy product rules

Canonical rules for reverse-proxy configuration patterns on WebServers AAS
(`WebServerAPI`, `/service/:key` for nginx WebServers). Domains and certificates
keep working as they do today: the user adds a domain and config on a WebServer
and points reverse proxying at a target server. Container-to-container VCN
connectivity (local socket-based or Tailscale) is a separate mechanism and is
not replaced by these HTTP routing rules.

## Reverse proxy dialog pattern

Instead of requiring hand-written nginx config for common proxying, a reusable
**Reverse proxy dialog** on the WebServer service page creates and edits a site
config (`CreateWebServerSite` / `PutWebServerConfig` + `SetWebServerSiteEnabled`
+ `ReloadWebServer`). Fields:

- Domain / subdomain (`server_name`), e.g. `app.example.ru`.
- Target upstream(s): host/IP (or resolvable name) and port to proxy to, plus
  standard `proxy_set_header` forwarding headers in generated nginx config.
- TLS / certificate choice (see below).
- Generated config is validated (`nginx -t` via existing save/validate path)
  before reload, and remains viewable through the existing configs UI.

When the target is a container inside a DinD, the target is the DinD's name and
the inner published port (`<dind-name>:<port>`). Velez ensures the WebServer
container is attached to `<dind>-net` so nginx reaches that address directly
over Docker networking without hairpinning through host-published ports.

## Subdomain proxy pattern

**Subdomain proxy** maps a subdomain such as `something.example.ru` to a server
named `something` using an nginx `upstream` block with `server` entries and
default **round-robin** load balancing across the listed backends:

- Domain input defaults upstream name/host suggestion from the subdomain prefix
  (`something.example.ru` → suggested upstream `something`), editable by the
  user.
- User can list one or more backend `server` endpoints (host:port, optional
  weights/backup kept minimal — round-robin default); multiple endpoints produce
  multiple `server` lines in the nginx `upstream` block, and `proxy_pass` points
  to that upstream group.
- Backend targets may be named servers/IPs or a DinD endpoint (same `<dind>-net`
  attachment rule as above).

## Certificate choice

Certificate handling is configurable per site/subdomain proxy:

- **Per-domain ACME cert (default):** user issues certificates for subdomains one
  by one by hand via the existing ACME flow (`Certs (ACME)` /
  `EnableAcmeCerts` / `EnableAcmeDnsCerts`).
- **Wildcard cert (for mass issuing):** user can select/enable a wildcard
  certificate such as `*.example.ru` (issued via existing DNS-ACME
  `EnableAcmeDnsCerts`) and apply it to matching subdomains so new subdomains do
  not each need a separate certificate issuance.
