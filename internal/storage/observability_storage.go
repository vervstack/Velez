package storage

import (
	"context"

	"go.vervstack.ru/Velez/internal/domain"
)

// ObservabilityStorage persists plugin config and per-service overrides durably
// in both Postgres (cluster) and local_state (single-node). It is intentionally
// NOT part of the wide Storage interface so test doubles do not break.
type ObservabilityStorage interface {
	GetConfig(ctx context.Context) (domain.ObservabilityConfig, error)
	SaveConfig(ctx context.Context, cfg domain.ObservabilityConfig) (domain.ObservabilityConfig, error)
	GetServiceOverride(ctx context.Context, serviceKey string) (domain.ServiceObservabilityOverride, error)
	ListServiceOverrides(ctx context.Context) (domain.ServiceObservabilityOverrides, error)
	UpsertServiceOverride(
		ctx context.Context, serviceKey string, cfg domain.ServiceObservabilityOverride,
	) (domain.ServiceObservabilityOverride, error)
	DeleteServiceOverride(ctx context.Context, serviceKey string) error
}

type ObservabilityProvider interface {
	Observability() ObservabilityStorage
}

func (c *Container) Observability() ObservabilityStorage {
	return ObservabilityOf(*c.impl.Load())
}

func ObservabilityOf(stg Storage) ObservabilityStorage {
	provider, ok := stg.(ObservabilityProvider)
	if !ok {
		return nil
	}

	return provider.Observability()
}
