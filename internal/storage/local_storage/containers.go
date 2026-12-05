package local_storage

import (
	"context"
	"database/sql"

	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
)

type containers struct{}

func (c *containers) WithTx(_ *sql.Tx) storage.ContainersStorage { return c }
func (c *containers) ListByNode(
	_ context.Context, _ int32, _ string,
) ([]containers_queries.ListContainersByNodeEnvironmentRow, error) {
	return []containers_queries.ListContainersByNodeEnvironmentRow{}, nil
}
func (c *containers) ListContainersByNodeEnvironment(
	_ context.Context, _ containers_queries.ListContainersByNodeEnvironmentParams,
) ([]containers_queries.ListContainersByNodeEnvironmentRow, error) {
	return []containers_queries.ListContainersByNodeEnvironmentRow{}, nil
}
func (c *containers) ListObservedContainers(
	_ context.Context, _ string,
) ([]containers_queries.ListObservedContainersRow, error) {
	return []containers_queries.ListObservedContainersRow{}, nil
}
func (c *containers) InsertObservedContainer(
	_ context.Context, _ containers_queries.InsertObservedContainerParams,
) error {
	return nil
}
func (c *containers) UpdateObservedContainer(
	_ context.Context, _ containers_queries.UpdateObservedContainerParams,
) error {
	return nil
}
func (c *containers) DeleteMissingContainers(
	_ context.Context, _ containers_queries.DeleteMissingContainersParams,
) error {
	return nil
}
func (c *containers) SetContainerDeployment(
	_ context.Context, _ containers_queries.SetContainerDeploymentParams,
) error {
	return nil
}
func (c *containers) ListContainersByDeployment(
	_ context.Context, _ sql.NullInt64,
) ([]containers_queries.VelezContainer, error) {
	return []containers_queries.VelezContainer{}, nil
}
func (c *containers) ListContainersByService(
	_ context.Context, _ sql.NullInt64,
) ([]containers_queries.VelezContainer, error) {
	return []containers_queries.VelezContainer{}, nil
}
func (c *containers) ListContainersByNode(
	_ context.Context, _ int32,
) ([]containers_queries.ListContainersByNodeRow, error) {
	return []containers_queries.ListContainersByNodeRow{}, nil
}
