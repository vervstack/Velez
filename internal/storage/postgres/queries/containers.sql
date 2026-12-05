-- name: InsertObservedContainer :exec
INSERT INTO velez.containers (node_id, docker_id, name, image, status, environment, runtime)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (node_id, docker_id) DO UPDATE SET
    environment = EXCLUDED.environment,
    runtime = COALESCE(velez.containers.runtime, EXCLUDED.runtime);

-- name: UpdateObservedContainer :exec
UPDATE velez.containers SET status = $3, runtime = $4, updated_at = now()
WHERE node_id = $1 AND docker_id = $2
  AND (status IS DISTINCT FROM $3 OR runtime IS DISTINCT FROM $4);

-- name: DeleteMissingContainers :exec
DELETE FROM velez.containers WHERE node_id = $1 AND NOT (docker_id = ANY(COALESCE(sqlc.arg(keep_ids)::text[], ARRAY[]::text[])));

-- name: SetContainerDeployment :exec
UPDATE velez.containers SET deployment_id = $3, updated_at = now()
WHERE node_id = $1 AND docker_id = $2 AND deployment_id IS DISTINCT FROM $3;

-- name: ListContainersByDeployment :many
SELECT c.* FROM velez.containers c WHERE c.deployment_id = $1;

-- name: ListContainersByService :many
SELECT c.* FROM velez.containers c
JOIN velez.deployments d ON d.id = c.deployment_id
JOIN velez.deployment_specifications s ON s.id = d.spec_id
WHERE s.service_id = $1;

-- name: ListContainersByNode :many
SELECT c.*, n.name AS node_name, d.spec_id, ds.service_id, svc.name AS service_name,
       ds.name AS specification_name, ds.verv_payload
FROM velez.containers c
JOIN velez.nodes n ON n.id = c.node_id
LEFT JOIN velez.deployments d ON d.id = c.deployment_id
LEFT JOIN velez.deployment_specifications ds ON ds.id = d.spec_id
LEFT JOIN velez.services svc ON svc.id = ds.service_id
WHERE c.node_id = $1;

-- name: ListContainersByNodeEnvironment :many
SELECT c.*, n.name AS node_name, d.spec_id, ds.service_id, svc.name AS service_name,
       ds.name AS specification_name, ds.verv_payload
FROM velez.containers c
JOIN velez.nodes n ON n.id = c.node_id
LEFT JOIN velez.deployments d ON d.id = c.deployment_id
LEFT JOIN velez.deployment_specifications ds ON ds.id = d.spec_id
LEFT JOIN velez.services svc ON svc.id = ds.service_id
WHERE c.node_id = $1
  AND c.deployment_id IS NOT NULL
  AND (c.environment = $2 OR c.environment = (
      SELECT e.suffix FROM velez.environments e WHERE e.name = $2
  ));

-- name: ListObservedContainers :many
SELECT c.*, n.name AS node_name, d.spec_id, ds.service_id, svc.name AS service_name,
       ds.name AS specification_name, ds.verv_payload
FROM velez.containers c
JOIN velez.nodes n ON n.id = c.node_id
LEFT JOIN velez.deployments d ON d.id = c.deployment_id
LEFT JOIN velez.deployment_specifications ds ON ds.id = d.spec_id
LEFT JOIN velez.services svc ON svc.id = ds.service_id
WHERE c.environment = $1
   OR c.environment = (SELECT e.suffix FROM velez.environments e WHERE e.name = $1);
