-- name: GetSettings :one
SELECT is_sysbox_enabled, is_sysbox_whitelist_ignored, is_auto_update_enabled,
       auto_update_check_period_seconds, is_self_upgrade_enabled, self_upgrade_track
FROM velez.settings
WHERE is_singleton;

-- name: UpsertSettings :one
INSERT INTO velez.settings (
    is_singleton, is_sysbox_enabled, is_sysbox_whitelist_ignored, is_auto_update_enabled,
    auto_update_check_period_seconds, is_self_upgrade_enabled, self_upgrade_track
)
VALUES (
    TRUE, COALESCE(sqlc.narg(is_sysbox_enabled)::BOOLEAN, FALSE),
    COALESCE(sqlc.narg(is_sysbox_whitelist_ignored)::BOOLEAN, FALSE),
    sqlc.narg(is_auto_update_enabled), sqlc.narg(auto_update_check_period_seconds),
    sqlc.narg(is_self_upgrade_enabled), sqlc.narg(self_upgrade_track)
)
ON CONFLICT (is_singleton) DO UPDATE
    SET is_sysbox_enabled = COALESCE(sqlc.narg(is_sysbox_enabled)::BOOLEAN, settings.is_sysbox_enabled),
        is_sysbox_whitelist_ignored = COALESCE(sqlc.narg(is_sysbox_whitelist_ignored)::BOOLEAN, settings.is_sysbox_whitelist_ignored),
        is_auto_update_enabled = COALESCE(EXCLUDED.is_auto_update_enabled, settings.is_auto_update_enabled),
        auto_update_check_period_seconds = COALESCE(EXCLUDED.auto_update_check_period_seconds, settings.auto_update_check_period_seconds),
        is_self_upgrade_enabled = COALESCE(EXCLUDED.is_self_upgrade_enabled, settings.is_self_upgrade_enabled),
        self_upgrade_track = COALESCE(EXCLUDED.self_upgrade_track, settings.self_upgrade_track),
        updated_at = NOW()
RETURNING is_sysbox_enabled, is_sysbox_whitelist_ignored, is_auto_update_enabled,
          auto_update_check_period_seconds, is_self_upgrade_enabled, self_upgrade_track;
