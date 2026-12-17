// Package couchdb_instances provides the postgres backend for
// storage.CouchdbInstancesStorage - see internal/storage/storage.go.
package couchdb_instances

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/couchdb_instances_queries"
)

type pgStorage struct {
	querier *couchdb_instances_queries.Queries
}

// NewPg builds a postgres-backed storage.CouchdbInstancesStorage on top of
// the sqlc-generated couchdb_instances_queries package.
func NewPg(db *sql.DB) storage.CouchdbInstancesStorage {
	return &pgStorage{
		querier: couchdb_instances_queries.New(db),
	}
}

func (p *pgStorage) UpsertCouchdbInstance(
	ctx context.Context, req domain.UpsertCouchdbInstanceReq,
) (domain.CouchdbInstance, error) {
	params := couchdb_instances_queries.UpsertCouchdbInstanceParams{
		ServiceID:     req.ServiceId,
		AdminUsername: req.AdminUsername,
		SecretRef:     req.SecretRef,
		Port:          req.Port,
	}

	row, err := p.querier.UpsertCouchdbInstance(ctx, params)
	if err != nil {
		return domain.CouchdbInstance{}, rerrors.Wrap(wrapCouchdbInstancesPgErr(err), "error upserting couchdb instance")
	}

	return couchdbInstanceFromRow(row), nil
}

func (p *pgStorage) GetCouchdbInstanceByServiceID(
	ctx context.Context, serviceID int64,
) (domain.CouchdbInstance, error) {
	row, err := p.querier.GetCouchdbInstanceByServiceID(ctx, serviceID)
	if err != nil {
		return domain.CouchdbInstance{}, rerrors.Wrap(
			wrapCouchdbInstancesPgErr(err), "error getting couchdb instance by service id",
		)
	}

	return couchdbInstanceFromRow(row), nil
}

func (p *pgStorage) ListCouchdbInstances(ctx context.Context) ([]domain.CouchdbInstance, error) {
	rows, err := p.querier.ListCouchdbInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(wrapCouchdbInstancesPgErr(err), "error listing couchdb instances")
	}

	out := make([]domain.CouchdbInstance, 0, len(rows))
	for _, row := range rows {
		out = append(out, couchdbInstanceFromRow(row))
	}

	return out, nil
}

func (p *pgStorage) DeleteCouchdbInstance(ctx context.Context, serviceID int64) error {
	err := p.querier.DeleteCouchdbInstance(ctx, serviceID)
	if err != nil {
		return rerrors.Wrap(wrapCouchdbInstancesPgErr(err), "error deleting couchdb instance")
	}

	return nil
}

func couchdbInstanceFromRow(row couchdb_instances_queries.VelezCouchdbInstance) domain.CouchdbInstance {
	return domain.CouchdbInstance{
		ServiceId:     row.ServiceID,
		AdminUsername: row.AdminUsername,
		SecretRef:     row.SecretRef,
		Port:          row.Port,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
}

func wrapCouchdbInstancesPgErr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return rerrors.Wrap(user_errors.ErrNotFound, err.Error())
	}

	var pqErr *pq.Error

	if errors.As(err, &pqErr) {
		switch pqErr.Code {
		case "23503":
			return rerrors.Wrap(user_errors.ErrNotFound, err.Error())
		case "23505":
			return rerrors.Wrap(user_errors.ErrStorageAlreadyExists, err.Error())
		}
	}

	return rerrors.Wrap(err)
}
