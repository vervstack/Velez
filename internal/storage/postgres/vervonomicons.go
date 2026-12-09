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

func (s *vervonomiconStorage) CompareAndSet(
	ctx context.Context, serviceName string, expected, replacement map[string][]byte,
) (bool, error) {
	if expected == nil && replacement == nil {
		exists, err := s.querier.VervonomiconExists(ctx, serviceName)
		if err != nil {
			return false, rerrors.Wrap(err, "error checking stored vervonomicon")
		}

		return !exists, nil
	}

	contents, err := json.Marshal(replacement)
	if err != nil {
		return false, rerrors.Wrap(err, "error encoding vervonomicon")
	}

	var count int64

	if expected == nil {
		params := vervonomicons_queries.InsertVervonomiconIfAbsentParams{ServiceName: serviceName, Files: contents}

		count, err = s.querier.InsertVervonomiconIfAbsent(ctx, params)
	} else {
		var previous []byte

		previous, err = json.Marshal(expected)
		if err != nil {
			return false, rerrors.Wrap(err, "error encoding expected vervonomicon")
		}

		if replacement == nil {
			params := vervonomicons_queries.DeleteVervonomiconIfMatchesParams{
				ServiceName: serviceName,
				Files:       previous,
			}

			count, err = s.querier.DeleteVervonomiconIfMatches(ctx, params)
		} else {
			params := vervonomicons_queries.UpdateVervonomiconIfMatchesParams{
				ServiceName: serviceName,
				Files:       contents,
				Files_2:     previous,
			}

			count, err = s.querier.UpdateVervonomiconIfMatches(ctx, params)
		}
	}

	if err != nil {
		return false, rerrors.Wrap(err, "error comparing and storing vervonomicon")
	}

	return count == 1, nil
}
