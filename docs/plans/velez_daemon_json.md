# Mounting host daemon.json into Velez (Settings + verv)

Date: 2026-12-24. Status: approved by user, implementing.

## Problem

Velez does not mount the host Docker daemon's `daemon.json` into its container:
`verv`'s `plugins/velez/deploy.go` mounts only `/var/run/docker.sock`, `/dev/disk`,
`/run` and the keys dir. `daemon.json` is read by dockerd, never by Velez itself —
mounting it into Velez's container gives Velez read/write access to the host file.

## Approved decisions (2026-12-24 quiz)

1. **Mount:** bind host `/etc/docker/daemon.json` (read-write) to
   `/etc/docker/daemon.json` inside the Velez container. If the host file does
   not exist, create it with `{}` before cutover so Docker does not create a
   directory; if the host path is a directory, fail before stopping Velez.
2. **Settings UI:** a `daemon.json` card on the Settings page.
   - Not mounted: empty block with a `Setup now` button. Clicking it restarts
     Velez with the added mount via the existing version self-upgrade mechanism
     (`selfswap.LaunchAutoUpgrade` supervisor flow) using Velez's current image.
   - Mounted: JSON editor with Save writing to the mounted file (in-place write,
     never rename — rename over a single-file bind mount fails with EBUSY).
     Content is validated as JSON. Applying changes to dockerd remains a manual
     step on the host; Velez does not restart the host Docker daemon.
3. **verv:** add a confirmation prompt only in `verv setup-server` asking whether
   to mount `daemon.json` into the Velez container. It passes a
   `--mount-daemon-json` flag to `deploy-velez`. `deploy-velez` itself has no
   extra interactive prompt and preserves an existing `daemon.json` mount on
   every redeploy/upgrade.

## Reuse of the self-upgrade flow

- `selfswap.LaunchDaemonConfigMount(ctx, cli, ownInspect, apiPort)` wraps the
  supervisor launch with target image = current `own.Config.Image`, an extra
  `/etc/docker` bind on the supervisor container (host access to create `{}`),
  and `EnvExtraBinds` / `EnvEnsureHostDaemonJSON` passed to the supervisor.
- Supervisor `runAutoUpgrade` ensures the host file exists before cutover and
  appends the extra bind (deduplicated by target) to cloned `HostConfig.Mounts`.
  Subsequent version upgrades already clone `HostConfig` and preserve mounts.

## Constraints

- Single-file bind mount writes must use open/truncate/write in place, never
  `os.Rename` from a temp file.
- `Setup now` refuses when another swap/upgrade is active
  (`selfswap.IsAutoUpgradeBlocked`) and is a no-op if the mount is already present.
- Changing Velez's container mounts via `verv` must also preserve them on plain
  `deploy-velez` upgrades, since `deploy-velez` builds `-v` args explicitly.
