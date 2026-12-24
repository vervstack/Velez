package dms

import (
	"context"
	"sort"
	"sync"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// Engine is the provider-agnostic contract for DNS/domain management engines.
type Engine interface {
	ValidateToken(ctx context.Context, token string) ([]domain.DmsZone, error)
	ListZones(ctx context.Context, token string) ([]domain.DmsZone, error)
	ListRecords(ctx context.Context, token, zoneID string) ([]domain.DnsRecord, error)
	CreateRecord(ctx context.Context, token string, rec domain.DnsRecord) (domain.DnsRecord, error)
	UpdateRecord(ctx context.Context, token string, rec domain.DnsRecord) (domain.DnsRecord, error)
	DeleteRecord(ctx context.Context, token, zoneID, recordID string) error
	AssignRecord(ctx context.Context, token, zoneID, name, targetIP string, proxied bool) (domain.DnsRecord, error)
}

// Registry stores DMS Engine implementations keyed by engine type.
type Registry struct {
	mu      sync.RWMutex
	engines map[string]Engine
}

// NewRegistry creates an empty Engine registry.
func NewRegistry() *Registry {
	return &Registry{
		engines: make(map[string]Engine),
	}
}

// Register adds or replaces an Engine for the given engine type.
func (r *Registry) Register(engineType string, e Engine) {
	r.mu.Lock()

	r.engines[engineType] = e
	r.mu.Unlock()
}

// Get returns the Engine for the given engine type or a user error if unknown.
func (r *Registry) Get(engineType string) (Engine, error) {
	r.mu.RLock()

	e, ok := r.engines[engineType]
	r.mu.RUnlock()

	if !ok {
		return nil, rerrors.Wrap(user_errors.ErrDmsEngineUnsupported)
	}

	return e, nil
}

// Types returns all registered engine type keys in sorted order.
func (r *Registry) Types() []string {
	r.mu.RLock()

	out := make([]string, 0, len(r.engines))
	for k := range r.engines {
		out = append(out, k)
	}

	r.mu.RUnlock()

	sort.Strings(out)

	return out
}
