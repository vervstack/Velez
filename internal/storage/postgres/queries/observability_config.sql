-- name: GetObservabilityConfig :one
SELECT id, is_singleton, config, created_at, updated_at
FROM velez.observability_settings
WHERE is_singleton = TRUE;

-- name: UpsertObservabilityConfig :one
INSERT INTO velez.observability_settings (is_singleton, config)
VALUES (TRUE, $1)
ON CONFLICT (is_singleton) DO UPDATE
    SET config = EXCLUDED.config,
        updated_at = NOW()
RETURNING id, is_singleton, config, created_at, updated_at;

-- name: GetServiceObservabilityOverride :one
SELECT id, service_key, config, created_at, updated_at
FROM velez.service_observability_overrides
WHERE service_key = $1;

-- name: ListServiceObservabilityOverrides :many
SELECT id, service_key, config, created_at, updated_at
FROM velez.service_observability_overrides;

-- name: UpsertServiceObservabilityOverride :one
INSERT INTO velez.service_observability_overrides (service_key, config)
VALUES ($1, $2)
ON CONFLICT (service_key) DO UPDATE
    SET config = EXCLUDED.config,
        updated_at = NOW()
RETURNING id, service_key, config, created_at, updated_at;

-- name: DeleteServiceObservabilityOverride :exec
DELETE FROM velez.service_observability_overrides
WHERE service_key = $1;
