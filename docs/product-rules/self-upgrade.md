# Self-upgrade tracks

Decision from Trello card [«Визуал выбора самообновления»](https://trello.com/c/ssqFtlsV) (approved 2026-12-27).

In `AutoUpdateSettingsDialog` (Self-upgrade section), the track selector is **4 vertically stacked
radio buttons**, not a horizontal `SegmentedControl` (the 3 horizontal buttons overflowed the dialog).

Top-to-bottom order, icon + version pattern + caption:

1. `SELF_UPGRADE_TRACK_MAJOR` (`= 3`, proto value added without renumbering `PATCH=0`, `MINOR=1`, `RC=2`):
   big circle containing `vX.0.0` — caption `every major version`.
   Backend behavior: cross-major stable upgrades are allowed (`semver.Major` restriction lifted);
   prereleases are still excluded. Picks the highest allowed tag.
2. `SELF_UPGRADE_TRACK_MINOR` (`= 1`): two small circles with `vX.Y.0` between them — caption
   `every minor version`. Existing behavior unchanged (minor bumps within current major).
3. `SELF_UPGRADE_TRACK_PATCH` (`= 0`, default): three small circles with `vX.Y.Z` — caption
   `every patch`. Existing behavior unchanged for backward compatibility (minor + patch within
   current major, prereleases excluded).
4. `SELF_UPGRADE_TRACK_RC` (`= 2`): circle with month/calendar and stars — caption
   `every release candidate`. Existing behavior unchanged (prereleases + stables within current major).

Icons are bespoke SVG badges specified by the card (explicit `width`/`height` in `rem`), rendered
inside full-width vertical option buttons with `radiogroup`/`radio` semantics (`aria-checked`).
Selected track is sent only on Save via `UpdateSettings.self_upgrade_track`; validation accepts `MAJOR=3`.
