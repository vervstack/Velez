package containers

import (
	"context"
	"database/sql"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
)

type pgStorage struct {
	*containers_queries.Queries
}

func NewPg(db *sql.DB) storage.ContainersStorage {
	return &pgStorage{Queries: containers_queries.New(db)}
}

func (p *pgStorage) WithTx(tx *sql.Tx) storage.ContainersStorage {
	return &pgStorage{Queries: p.Queries.WithTx(tx)}
}

func (p *pgStorage) ListByNode(
	ctx context.Context, nodeId int32, environment string,
) ([]containers_queries.ListContainersByNodeEnvironmentRow, error) {
	return ListByNode(ctx, p, nodeId, environment)
}

func (p *pgStorage) ListObservedContainers(
	ctx context.Context, environment string,
) ([]containers_queries.ListObservedContainersRow, error) {
	rows, err := p.Queries.ListObservedContainers(ctx, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing observed containers")
	}

	return rows, nil
}
