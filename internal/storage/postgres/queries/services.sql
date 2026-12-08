-- name: UpsertService :exec
INSERT INTO velez.services (name, display_name)
VALUES ($1, $2)
ON CONFLICT (name) DO UPDATE
    SET display_name = EXCLUDED.display_name;

-- name: CreateAdoptedService :one
INSERT INTO velez.services (name, display_name)
VALUES ($1, $2)
RETURNING id;

-- name: GetByName :one
SELECT *
FROM velez.services
WHERE name = $1
    FETCH FIRST 1 ROWS ONLY;

-- name: DeleteByName :exec
WITH removed_vervonomicon AS (
    DELETE FROM velez.vervonomicons WHERE service_name = $1
)
DELETE FROM velez.services
WHERE name = $1;

-- name: DeleteAdoptedService :one
WITH removed_service AS (
    DELETE FROM velez.services WHERE id = $1 AND name = $2 RETURNING name
), removed_vervonomicon AS (
    DELETE FROM velez.vervonomicons WHERE service_name IN (SELECT name FROM removed_service)
)
SELECT count(*) FROM removed_service;
