-- name: GetVervonomicon :one
SELECT files FROM velez.vervonomicons WHERE service_name = $1;

-- name: PutVervonomicon :exec
INSERT INTO velez.vervonomicons (service_name, files)
VALUES ($1, $2)
ON CONFLICT (service_name) DO UPDATE SET files = EXCLUDED.files;

-- name: InsertVervonomiconIfAbsent :execrows
INSERT INTO velez.vervonomicons (service_name, files)
VALUES ($1, $2) ON CONFLICT (service_name) DO NOTHING;

-- name: UpdateVervonomiconIfMatches :execrows
UPDATE velez.vervonomicons SET files = $2
WHERE service_name = $1 AND files = $3;

-- name: DeleteVervonomiconIfMatches :execrows
DELETE FROM velez.vervonomicons WHERE service_name = $1 AND files = $2;

-- name: VervonomiconExists :one
SELECT EXISTS(SELECT 1 FROM velez.vervonomicons WHERE service_name = $1);
