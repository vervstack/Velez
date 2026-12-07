-- +goose Up
-- +goose StatementBegin

-- Service removal deletes the deployment while the observed containers row
-- (migrations/20261205120000_observed_containers.sql) still references it.
-- Same fix as 20261004110000_services_remove_cascade.sql: cascade the delete.
ALTER TABLE velez.containers
    DROP CONSTRAINT containers_deployment_id_fkey,
    ADD CONSTRAINT containers_deployment_id_fkey
        FOREIGN KEY (deployment_id) REFERENCES velez.deployments (id) ON DELETE CASCADE;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE velez.containers
    DROP CONSTRAINT containers_deployment_id_fkey,
    ADD CONSTRAINT containers_deployment_id_fkey
        FOREIGN KEY (deployment_id) REFERENCES velez.deployments (id);

-- +goose StatementEnd
