-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS velez.observability_settings
(
    id           UUID        NOT NULL PRIMARY KEY DEFAULT gen_random_uuid(),
    is_singleton BOOLEAN     NOT NULL DEFAULT TRUE UNIQUE CHECK (is_singleton),
    -- Opaque plugin settings document (links, URL templates, log scrape lists):
    -- never filtered or joined on inner JSON keys, only read and written whole.
    config       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO velez.observability_settings (is_singleton)
VALUES (TRUE)
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS velez.service_observability_overrides
(
    id         UUID        NOT NULL PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Verv service name (VERV_SERVICE); service_key stores the unique name.
    service_key TEXT       NOT NULL UNIQUE,
    -- Opaque per-service observability overrides document (never filtered by inner keys).
    config     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS velez.service_observability_overrides;
DROP TABLE IF EXISTS velez.observability_settings;

-- +goose StatementEnd
