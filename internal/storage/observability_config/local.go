package observability_config

import (
	"context"
	"maps"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/storage"
)

type localStore struct {
	state node_clients.StateManager
}

func NewLocal(stateManager node_clients.StateManager) storage.ObservabilityStorage {
	return &localStore{state: stateManager}
}

func (s *localStore) GetConfig(_ context.Context) (domain.ObservabilityConfig, error) {
	cfg := s.state.Get().Settings.ObservabilityConfig
	if cfg == nil {
		return domain.DefaultObservabilityConfig(), nil
	}

	return withDefaults(*cfg), nil
}

func (s *localStore) SaveConfig(
	_ context.Context, cfg domain.ObservabilityConfig,
) (domain.ObservabilityConfig, error) {
	state := s.state.GetForUpdate()
	copied := withDefaults(cfg)
	stored := cloneConfig(copied)

	state.Settings.ObservabilityConfig = &stored

	err := s.state.SaveAndRelease(state)
	if err != nil {
		return domain.ObservabilityConfig{}, rerrors.Wrap(err, "error persisting local observability config")
	}

	return cloneConfig(copied), nil
}

func (s *localStore) GetServiceOverride(
	_ context.Context, serviceKey string,
) (domain.ServiceObservabilityOverride, error) {
	overrides := s.state.Get().Settings.ObservabilityOverrides

	return cloneOverride(overrides[serviceKey]), nil
}

func (s *localStore) ListServiceOverrides(
	_ context.Context,
) (domain.ServiceObservabilityOverrides, error) {
	src := s.state.Get().Settings.ObservabilityOverrides
	out := make(map[string]domain.ServiceObservabilityOverride, len(src))

	for k, v := range src {
		out[k] = cloneOverride(v)
	}

	return out, nil
}

func (s *localStore) UpsertServiceOverride(
	_ context.Context, serviceKey string, cfg domain.ServiceObservabilityOverride,
) (domain.ServiceObservabilityOverride, error) {
	state := s.state.GetForUpdate()
	overrides := maps.Clone(state.Settings.ObservabilityOverrides)

	if overrides == nil {
		overrides = make(map[string]domain.ServiceObservabilityOverride, 1)
	}

	stored := cloneOverride(cfg)

	overrides[serviceKey] = stored
	state.Settings.ObservabilityOverrides = overrides

	err := s.state.SaveAndRelease(state)
	if err != nil {
		return domain.ServiceObservabilityOverride{}, rerrors.Wrap(err, "error persisting service observability override")
	}

	return cloneOverride(stored), nil
}

func (s *localStore) DeleteServiceOverride(_ context.Context, serviceKey string) error {
	state := s.state.GetForUpdate()
	overrides := maps.Clone(state.Settings.ObservabilityOverrides)
	delete(overrides, serviceKey)

	state.Settings.ObservabilityOverrides = overrides

	err := s.state.SaveAndRelease(state)
	if err != nil {
		return rerrors.Wrap(err, "error deleting service observability override")
	}

	return nil
}
