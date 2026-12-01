-- +goose Up
ALTER TABLE velez.settings
    ADD COLUMN is_auto_update_enabled BOOLEAN,
    ADD COLUMN auto_update_check_period_seconds BIGINT,
    ADD COLUMN is_self_upgrade_enabled BOOLEAN,
    ADD COLUMN self_upgrade_track INTEGER;

-- +goose Down
ALTER TABLE velez.settings
    DROP COLUMN self_upgrade_track,
    DROP COLUMN is_self_upgrade_enabled,
    DROP COLUMN auto_update_check_period_seconds,
    DROP COLUMN is_auto_update_enabled;
