-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS velez.couchdb_instances
(
    service_id     INT8        NOT NULL PRIMARY KEY REFERENCES velez.services (id) ON DELETE CASCADE,
    admin_username TEXT        NOT NULL,
    secret_ref     TEXT        NOT NULL,
    port           INT4        NOT NULL DEFAULT 5984,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS velez.couchdb_instances;

-- +goose StatementEnd
