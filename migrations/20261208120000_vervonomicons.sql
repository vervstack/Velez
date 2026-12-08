-- +goose Up
CREATE TABLE velez.vervonomicons (
    service_name TEXT PRIMARY KEY,
    files JSONB NOT NULL
);
COMMENT ON COLUMN velez.vervonomicons.files IS 'Opaque descriptor files; storage does not query their contents.';

-- +goose Down
DROP TABLE velez.vervonomicons;
