-- name: UpsertCron :exec
INSERT INTO velez.cron_jobs (service_name, environment, name, schedule, is_disabled, payload)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (service_name, environment, name) DO UPDATE
SET schedule = EXCLUDED.schedule, is_disabled = EXCLUDED.is_disabled, payload = EXCLUDED.payload;

-- name: ListCrons :many
SELECT * FROM velez.cron_jobs ORDER BY service_name, environment, name;

-- name: GetCron :one
SELECT * FROM velez.cron_jobs WHERE service_name = $1 AND environment = $2 AND name = $3;

-- name: DeleteCron :exec
DELETE FROM velez.cron_jobs WHERE service_name = $1 AND environment = $2 AND name = $3;

-- name: UpsertCronRun :exec
INSERT INTO velez.cron_runs (service_name, environment, name, started_at, finished_at, status, exit_code, error)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (service_name, environment, name, started_at) DO UPDATE
SET finished_at = EXCLUDED.finished_at, status = EXCLUDED.status, exit_code = EXCLUDED.exit_code, error = EXCLUDED.error
WHERE velez.cron_runs.status = 'running';

-- name: ListCronRuns :many
SELECT * FROM velez.cron_runs WHERE service_name = $1 AND environment = $2 AND name = $3 ORDER BY started_at ASC;

-- name: PruneCronRuns :exec
DELETE FROM velez.cron_runs AS r WHERE r.service_name = $1 AND r.environment = $2 AND r.name = $3 AND r.status <> 'running' AND r.started_at NOT IN
(SELECT r2.started_at FROM velez.cron_runs AS r2 WHERE r2.service_name = $1 AND r2.environment = $2 AND r2.name = $3 ORDER BY r2.started_at DESC LIMIT 20);

-- name: LockCron :one
SELECT name FROM velez.cron_jobs WHERE service_name = $1 AND environment = $2 AND name = $3 FOR UPDATE;

-- name: HasActiveCronRun :one
SELECT EXISTS(SELECT 1 FROM velez.cron_runs WHERE service_name = $1 AND environment = $2 AND name = $3 AND status = 'running');

-- name: InsertCronSlot :one
INSERT INTO velez.cron_slots (service_name, environment, name, scheduled_at)
VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING RETURNING scheduled_at;

-- name: PruneCronSlots :exec
DELETE FROM velez.cron_slots WHERE scheduled_at < now() - INTERVAL '2 days';

-- name: FailStaleCronRuns :exec
UPDATE velez.cron_runs SET status = 'failed', finished_at = now(), error = 'run exceeded recovery threshold'
WHERE status = 'running' AND started_at < now() - INTERVAL '1 hour';
