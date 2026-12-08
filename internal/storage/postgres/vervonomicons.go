package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"go.redsock.ru/rerrors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/vervonomicons_queries"
)

type vervonomiconStorage struct {
	querier vervonomicons_queries.Querier
}

func newVervonomiconStorage(db *sql.DB) *vervonomiconStorage {
	return &vervonomiconStorage{querier: vervonomicons_queries.New(db)}
}

func (s *vervonomiconStorage) Get(ctx context.Context, serviceName string) (map[string][]byte, error) {
	contents, err := s.querier.GetVervonomicon(ctx, serviceName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	var files map[string][]byte

	err = json.Unmarshal(contents, &files)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding stored vervonomicon")
	}

	return files, nil
}

func (s *vervonomiconStorage) Put(ctx context.Context, serviceName string, files map[string][]byte) error {
	contents, err := json.Marshal(files)
	if err != nil {
		return rerrors.Wrap(err, "error encoding vervonomicon")
	}

	params := vervonomicons_queries.PutVervonomiconParams{ServiceName: serviceName, Files: contents}

	err = s.querier.PutVervonomicon(ctx, params)
	if err != nil {
		return rerrors.Wrap(err, "error storing vervonomicon")
	}

	return nil
}
