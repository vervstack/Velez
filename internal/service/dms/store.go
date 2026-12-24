package dms

import (
	"context"
	"encoding/json"
	"sort"
	"sync"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	metadataKey  = "__velez_dms_metadata__"
	metadataFile = "metadata.json"
)

type instanceRecord struct {
	Instance domain.DmsInstance    `json:"instance"`
	Tokens   []domain.DmsTokenMeta `json:"tokens"`
	Zones    []domain.DmsZone      `json:"zones"`
}

var metadataMutex sync.RWMutex

type metadataStore struct {
	store storage.VervonomiconStorage
}

func HasInstance(ctx context.Context, vs storage.VervonomiconStorage, name string) bool {
	store := newMetadataStore(vs)
	_, err := store.getInstance(ctx, name)

	return err == nil
}

func newMetadataStore(store storage.VervonomiconStorage) *metadataStore {
	return &metadataStore{store: store}
}

func (s *metadataStore) putInstance(ctx context.Context, inst domain.DmsInstance) error {
	metadataMutex.Lock()
	defer metadataMutex.Unlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rec := data[inst.Name]

	rec.Instance = inst
	data[inst.Name] = rec

	return s.saveLocked(ctx, data)
}

func (s *metadataStore) getInstance(ctx context.Context, name string) (domain.DmsInstance, error) {
	metadataMutex.RLock()
	defer metadataMutex.RUnlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return domain.DmsInstance{}, rerrors.Wrap(err)
	}

	rec, ok := data[name]
	if !ok {
		return domain.DmsInstance{}, rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	return rec.Instance, nil
}

func (s *metadataStore) listInstances(ctx context.Context) ([]domain.DmsInstance, error) {
	metadataMutex.RLock()
	defer metadataMutex.RUnlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := make([]domain.DmsInstance, 0, len(data))
	for _, rec := range data {
		out = append(out, rec.Instance)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})

	return out, nil
}

func (s *metadataStore) deleteInstance(ctx context.Context, name string) ([]domain.DmsTokenMeta, error) {
	metadataMutex.Lock()
	defer metadataMutex.Unlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	rec, ok := data[name]
	if !ok {
		return nil, rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	tokens := append([]domain.DmsTokenMeta(nil), rec.Tokens...)

	delete(data, name)

	err = s.saveLocked(ctx, data)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return tokens, nil
}

func (s *metadataStore) addTokenAndZones(
	ctx context.Context,
	instanceName string,
	meta domain.DmsTokenMeta,
	zones []domain.DmsZone,
) error {
	metadataMutex.Lock()
	defer metadataMutex.Unlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rec, ok := data[instanceName]
	if !ok {
		return rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	rec.Tokens = append(rec.Tokens, meta)

	// Merge zones, associating each discovered zone with this token.
	zoneByID := make(map[string]domain.DmsZone, len(rec.Zones)+len(zones))
	for _, z := range rec.Zones {
		zoneByID[z.ID] = z
	}

	for _, z := range zones {
		z.TokenID = meta.ID
		zoneByID[z.ID] = z
	}

	merged := make([]domain.DmsZone, 0, len(zoneByID))
	for _, z := range zoneByID {
		merged = append(merged, z)
	}

	sort.Slice(merged, func(i, j int) bool {
		return merged[i].Name < merged[j].Name
	})

	rec.Zones = merged
	data[instanceName] = rec

	return s.saveLocked(ctx, data)
}

func (s *metadataStore) listTokens(ctx context.Context, instanceName string) ([]domain.DmsTokenMeta, error) {
	metadataMutex.RLock()
	defer metadataMutex.RUnlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	rec, ok := data[instanceName]
	if !ok {
		return nil, rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	out := make([]domain.DmsTokenMeta, len(rec.Tokens))
	copy(out, rec.Tokens)

	return out, nil
}

func (s *metadataStore) deleteToken(ctx context.Context, instanceName, tokenID string) (domain.DmsTokenMeta, error) {
	metadataMutex.Lock()
	defer metadataMutex.Unlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return domain.DmsTokenMeta{}, rerrors.Wrap(err)
	}

	rec, ok := data[instanceName]
	if !ok {
		return domain.DmsTokenMeta{}, rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	var removed domain.DmsTokenMeta

	found := false
	filteredTokens := make([]domain.DmsTokenMeta, 0, len(rec.Tokens))

	for _, t := range rec.Tokens {
		if t.ID == tokenID {
			removed = t
			found = true

			continue
		}

		filteredTokens = append(filteredTokens, t)
	}

	if !found {
		return domain.DmsTokenMeta{}, rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	filteredZones := make([]domain.DmsZone, 0, len(rec.Zones))
	for _, z := range rec.Zones {
		if z.TokenID == tokenID {
			continue
		}

		filteredZones = append(filteredZones, z)
	}

	rec.Tokens = filteredTokens
	rec.Zones = filteredZones
	data[instanceName] = rec

	err = s.saveLocked(ctx, data)
	if err != nil {
		return domain.DmsTokenMeta{}, rerrors.Wrap(err)
	}

	return removed, nil
}

func (s *metadataStore) listZones(ctx context.Context, instanceName string) ([]domain.DmsZone, error) {
	metadataMutex.RLock()
	defer metadataMutex.RUnlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	rec, ok := data[instanceName]
	if !ok {
		return nil, rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	out := make([]domain.DmsZone, len(rec.Zones))
	copy(out, rec.Zones)

	return out, nil
}

func (s *metadataStore) getZoneTokenID(ctx context.Context, instanceName, zoneID string) (string, error) {
	metadataMutex.RLock()
	defer metadataMutex.RUnlock()

	data, err := s.loadLocked(ctx)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	rec, ok := data[instanceName]
	if !ok {
		return "", rerrors.Wrap(user_errors.ErrStorageNotFound)
	}

	for _, z := range rec.Zones {
		if z.ID == zoneID {
			return z.TokenID, nil
		}
	}

	return "", rerrors.Wrap(user_errors.ErrStorageNotFound)
}

func (s *metadataStore) loadLocked(ctx context.Context) (map[string]instanceRecord, error) {
	files, err := s.store.Get(ctx, metadataKey)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading dms metadata")
	}

	data := make(map[string]instanceRecord)
	if len(files[metadataFile]) == 0 {
		return data, nil
	}

	err = json.Unmarshal(files[metadataFile], &data)
	if err != nil {
		return nil, rerrors.Wrap(err, "error unmarshaling dms metadata")
	}

	return data, nil
}

func (s *metadataStore) saveLocked(ctx context.Context, data map[string]instanceRecord) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return rerrors.Wrap(err, "error marshaling dms metadata")
	}

	files := map[string][]byte{metadataFile: encoded}

	err = s.store.Put(ctx, metadataKey, files)
	if err != nil {
		return rerrors.Wrap(err, "error storing dms metadata")
	}

	return nil
}
