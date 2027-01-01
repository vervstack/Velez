// Package observability_config implements durable observability plugin settings.
package observability_config

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/observability_queries"
)

type pgStore struct {
	querier observability_queries.Querier
}

func NewPg(db *sql.DB) storage.ObservabilityStorage {
	return &pgStore{querier: observability_queries.New(db)}
}

func (s *pgStore) GetConfig(ctx context.Context) (domain.ObservabilityConfig, error) {
	row, err := s.querier.GetObservabilityConfig(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultObservabilityConfig(), nil
	}

	if err != nil {
		return domain.ObservabilityConfig{}, rerrors.Wrap(err, "error reading observability settings")
	}

	return decodeConfig(row.Config), nil
}

func (s *pgStore) SaveConfig(
	ctx context.Context, cfg domain.ObservabilityConfig,
) (domain.ObservabilityConfig, error) {
	raw, err := json.Marshal(withDefaults(cfg))
	if err != nil {
		return domain.ObservabilityConfig{}, rerrors.Wrap(err, "error encoding observability settings")
	}

	row, err := s.querier.UpsertObservabilityConfig(ctx, raw)
	if err != nil {
		return domain.ObservabilityConfig{}, rerrors.Wrap(err, "error saving observability settings")
	}

	return decodeConfig(row.Config), nil
}

func (s *pgStore) GetServiceOverride(
	ctx context.Context, serviceKey string,
) (domain.ServiceObservabilityOverride, error) {
	row, err := s.querier.GetServiceObservabilityOverride(ctx, serviceKey)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ServiceObservabilityOverride{}, nil
	}

	if err != nil {
		return domain.ServiceObservabilityOverride{}, rerrors.Wrap(err, "error reading service observability override")
	}

	return decodeOverride(row.Config), nil
}

func (s *pgStore) ListServiceOverrides(
	ctx context.Context,
) (domain.ServiceObservabilityOverrides, error) {
	rows, err := s.querier.ListServiceObservabilityOverrides(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing service observability overrides")
	}

	out := make(map[string]domain.ServiceObservabilityOverride, len(rows))
	for _, row := range rows {
		out[row.ServiceKey] = decodeOverride(row.Config)
	}

	return out, nil
}

func (s *pgStore) UpsertServiceOverride(
	ctx context.Context, serviceKey string, cfg domain.ServiceObservabilityOverride,
) (domain.ServiceObservabilityOverride, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return domain.ServiceObservabilityOverride{}, rerrors.Wrap(err, "error encoding service observability override")
	}

	params := observability_queries.UpsertServiceObservabilityOverrideParams{
		ServiceKey: serviceKey,
		Config:     raw,
	}

	row, err := s.querier.UpsertServiceObservabilityOverride(ctx, params)
	if err != nil {
		return domain.ServiceObservabilityOverride{}, rerrors.Wrap(err, "error saving service observability override")
	}

	return decodeOverride(row.Config), nil
}

func (s *pgStore) DeleteServiceOverride(ctx context.Context, serviceKey string) error {
	err := s.querier.DeleteServiceObservabilityOverride(ctx, serviceKey)
	if err != nil {
		return rerrors.Wrap(err, "error deleting service observability override")
	}

	return nil
}

func decodeConfig(raw []byte) domain.ObservabilityConfig {
	cfg := domain.ObservabilityConfig{}

	err := json.Unmarshal(raw, &cfg)
	if err != nil {
		return domain.DefaultObservabilityConfig()
	}

	return withDefaults(cfg)
}

func decodeOverride(raw []byte) domain.ServiceObservabilityOverride {
	ov := domain.ServiceObservabilityOverride{}

	err := json.Unmarshal(raw, &ov)
	if err != nil {
		return domain.ServiceObservabilityOverride{}
	}

	return cloneOverride(ov)
}
