-- name: UpsertCouchdbInstance :one
INSERT INTO velez.couchdb_instances (service_id, admin_username, secret_ref, port)
VALUES ($1, $2, $3, $4)
ON CONFLICT (service_id) DO UPDATE
    SET admin_username = EXCLUDED.admin_username,
        secret_ref     = EXCLUDED.secret_ref,
        port           = EXCLUDED.port,
        updated_at     = NOW()
RETURNING service_id, admin_username, secret_ref, port, created_at, updated_at;

-- name: GetCouchdbInstanceByServiceID :one
SELECT service_id, admin_username, secret_ref, port, created_at, updated_at
FROM velez.couchdb_instances
WHERE service_id = $1;

-- name: ListCouchdbInstances :many
SELECT service_id, admin_username, secret_ref, port, created_at, updated_at
FROM velez.couchdb_instances
ORDER BY service_id;

-- name: DeleteCouchdbInstance :exec
DELETE FROM velez.couchdb_instances
WHERE service_id = $1;
