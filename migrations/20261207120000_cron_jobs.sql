-- +goose Up
CREATE TABLE velez.cron_jobs (
    service_name TEXT NOT NULL,
    environment TEXT NOT NULL,
    name TEXT NOT NULL,
    schedule TEXT NOT NULL,
    is_disabled BOOLEAN NOT NULL DEFAULT FALSE,
    payload JSONB NOT NULL,
    PRIMARY KEY (service_name, environment, name)
);
COMMENT ON COLUMN velez.cron_jobs.payload IS 'Opaque execution configuration; storage does not query its contents.';

CREATE TABLE velez.cron_runs (
    service_name TEXT NOT NULL,
    environment TEXT NOT NULL,
    name TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    status TEXT NOT NULL,
    exit_code INTEGER,
    error TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (service_name, environment, name, started_at),
    FOREIGN KEY (service_name, environment, name) REFERENCES velez.cron_jobs (service_name, environment, name) ON DELETE CASCADE
);

CREATE TABLE velez.cron_slots (
    service_name TEXT NOT NULL,
    environment TEXT NOT NULL,
    name TEXT NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (service_name, environment, name, scheduled_at),
    FOREIGN KEY (service_name, environment, name) REFERENCES velez.cron_jobs (service_name, environment, name) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE velez.cron_slots;
DROP TABLE velez.cron_runs;
DROP TABLE velez.cron_jobs;
