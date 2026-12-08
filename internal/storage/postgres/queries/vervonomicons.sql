-- name: GetVervonomicon :one
SELECT files FROM velez.vervonomicons WHERE service_name = $1;

-- name: PutVervonomicon :exec
INSERT INTO velez.vervonomicons (service_name, files)
VALUES ($1, $2)
ON CONFLICT (service_name) DO UPDATE SET files = EXCLUDED.files;
