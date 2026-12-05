-- +goose Up
ALTER TABLE velez.nodes ADD COLUMN mem_used_bytes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE velez.nodes ADD COLUMN mem_total_bytes BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE velez.nodes DROP COLUMN mem_used_bytes;
ALTER TABLE velez.nodes DROP COLUMN mem_total_bytes;
