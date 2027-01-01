# Known Pitfalls

## Never normalize a value through a pointer field a caller owns

A request struct with a pointer field (`*velez_api.ListSmerds_Request.Name`) is often built as
`&callerOwnedField`, not a copy — e.g. `verv_services.List`/`.Get` build
`&velez_api.ListSmerds_Request{Name: &svc.Name}` pointing straight at their own
`domain.Service.Name`/`domain.ServiceBaseInfo.Name` field. `container_manager.ListSmerds` used to
lowercase its filter in place (`*req.Name = strings.ToLower(req.GetName())`) to normalize the
Docker name filter, which silently rewrote the caller's `svc.Name` too — every service name with an
uppercase letter (any satellite instance a caller names itself: runner, registry, pgaas) came back
from `ListServices` already lowercased, and the exact name the UI then fed back into `GetService`
no longer matched the real, case-sensitive `VervServiceLabel` on the container, 404ing a service
the list had just handed out (`not found:error getting service by name from storage:error
getting service info`). Fixed in `smerd_list.go` by building a fresh
`*velez_api.ListSmerds_Request` instead of mutating through the shared pointer. No linter catches
this — a pointer field being caller-owned vs. callee-owned isn't visible from the callee's
signature. Before mutating through any pointer field on an incoming request/response struct, copy
the value out (or build a new struct) instead. Regression coverage:
`tests/e2e/suite_service_list_case_test.go`.

## Docker's `name` filter is an unanchored substring match

Never use `ListSmerds_Request.Name` to select a service's containers (removing `dind` also matched
`dind-gitlab`); filter by the exact `Label: {VERV_SERVICE: name}` instead. `VervService.Remove`
also refuses (`ErrServiceHasDependents`, listing the dependents) while `VERV_DEPENDS_ON` callers or
runners on the service's DinD exist.

## UpgradeDeploy alone does not recreate containers synchronously

`vervServices.UpgradeDeploy` only inserts a `SCHEDULEDUPGRADE` row consumed asynchronously by
`deploy_watcher`; `UpgradeSmerd`'s `captureOldContainerJob` rebuilds `CreateSmerd_Request` from
the old container and applies `PortsOverride`/`VolumesOverride`/`Extra*` (and `CommandOverride`
from `78094e73`). Verify `deploy_watcher` forwards the intended spec diffs and set
`stop_old_first` for DinD so old and new daemons never share `/var/lib/docker` or host ports.
Inside a job, poll deployment status in the DB rather than assuming a single job worker (the
taskWorker runs 4 goroutines). Also: `UpgradeSmerd` does not forward removed DinD networks —
known test failure on `Test_Runner_UpdateConfig_RedeployRewritesDindLabel`.

## docker:dind --tlsverify covers every TCP listener on the daemon

`dockerd --tlsverify` applies to every TCP socket — there is no plaintext `2375` next to mTLS on
the same port. For mTLS-exposed DinD keep `DOCKER_TLS_CERTDIR=""` and pass explicit `-H tcp://0.0.0.0:2375
--tlsverify ...` flags (note `parser.FromCommand` splits `Command` on spaces), and write the PEMs
onto the certs volume via a helper container before `deploy_dind` so dockerd does not crash-loop
while waiting for cert files. Clients then need TLS + client certs on `2375` (or use the published
mTLS port separately from any inner-network plaintext listener).


## Alloy Docker label meta-labels and Velez container networking

Prometheus `discovery.docker` meta labels only replace `.` in Docker label keys — they do
not lowercase uppercase letters. For `VERV_SERVICE` the meta label is `__meta_docker_container_label_VERV_SERVICE`,
and cAdvisor exposes container labels with its own `container_label_` prefix as `container_label_VERV_SERVICE`
(config verified in `internal/service/service_manager/observability/alloy_config.go`).
Always confirm label casing against a real Alloy scrape target dump rather than guessing.

Alloy v1.9 takes its config path positionally (`run /etc/alloy/config.alloy`), not
`--config.file`. When Velez runs in a container (e2e DinD, self-swap), probing
`127.0.0.1:<publishedHostPort>` hits Velez's own loopback — probe container IPs on a shared
Docker network instead (and try loopback host ports only as an extra candidate when Velez
runs on the host). Send config reload to `POST /-/reload` or `SIGHUP` so service containers
and Alloy itself are not recreated.

Loki's default old-sample rejection drops an entire push batch if it mixes fresh lines with
old backlog timestamps from container log files; Alloy's log pipeline drops lines older than
24h before `loki.write`. Tempo defaults (`trace_idle_period` 10s, long block flush) make
TraceQL `/api/search` lag behind ID lookup (`/api/v2/traces/<id>`); the AAS local config sets
`ingester.trace_idle_period: 1s` and `max_block_duration: 5s` so TraceQL dashboards find new
traces promptly. Finally, `docker rm -v` removes only anonymous volumes — named volumes such
as `velez_alloy_data` must be removed explicitly in tests and Drop cleanup.
