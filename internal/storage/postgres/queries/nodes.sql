-- name: InitNode :exec
INSERT INTO velez.nodes (name, region) VALUES (CURRENT_USER, $1)
ON CONFLICT (name) DO NOTHING;

-- name: GetOwnRegion :one
SELECT region FROM velez.nodes WHERE name = CURRENT_USER;

-- name: UpdateOnline :exec
UPDATE velez.nodes
SET last_online = now(), cpu_percent = $1, mem_percent = $2,
    mem_used_bytes = $3, mem_total_bytes = $4
WHERE name = CURRENT_USER;

-- name: GetOwnNodeId :one
SELECT id FROM velez.nodes WHERE name = CURRENT_USER;
