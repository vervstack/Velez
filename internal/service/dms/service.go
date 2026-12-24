package dms

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

type ServiceInventory interface {
	UpsertService(ctx context.Context, name, displayName string) error
	Delete(ctx context.Context, name string) error
}

// Service implements core DMS business logic against Engine Registry and secrets.Store.
type Service struct {
	registry *Registry
	secrets  secrets.Store
	meta     *metadataStore
	services ServiceInventory
}

// NewService constructs a DMS Service.
func NewService(
	registry *Registry,
	secretStore secrets.Store,
	metaStore storage.VervonomiconStorage,
	services ServiceInventory,
) *Service {
	if registry == nil {
		registry = NewRegistry()
	}

	return &Service{
		registry: registry,
		secrets:  secretStore,
		meta:     newMetadataStore(metaStore),
		services: services,
	}
}

// Registry returns the underlying Engine registry.
func (s *Service) Registry() *Registry {
	return s.registry
}

// CreateInstance registers a DMS instance record (called by the create_dms_instance job).
func (s *Service) CreateInstance(
	ctx context.Context,
	name,
	engineType,
	environment string,
) (domain.DmsInstance, error) {
	if name == "" {
		return domain.DmsInstance{}, rerrors.Wrap(user_errors.ErrDmsNameRequired)
	}

	if engineType == "" {
		return domain.DmsInstance{}, rerrors.Wrap(user_errors.ErrDmsEngineUnsupported)
	}

	_, err := s.registry.Get(engineType)
	if err != nil {
		return domain.DmsInstance{}, rerrors.Wrap(err)
	}

	inst := domain.DmsInstance{
		Name:        name,
		EngineType:  engineType,
		ServiceKey:  name,
		Environment: environment,
		CreatedAt:   time.Now().UTC(),
	}

	err = s.meta.putInstance(ctx, inst)
	if err != nil {
		return domain.DmsInstance{}, rerrors.Wrap(err)
	}

	err = s.services.UpsertService(ctx, name, name)
	if err != nil {
		return domain.DmsInstance{}, rerrors.Wrap(err, "error registering dms service")
	}

	return inst, nil
}

// ListInstances returns all DMS instances.
func (s *Service) ListInstances(ctx context.Context) ([]domain.DmsInstance, error) {
	return s.meta.listInstances(ctx)
}

// GetInstance returns a single DMS instance by name.
func (s *Service) GetInstance(ctx context.Context, name string) (domain.DmsInstance, error) {
	return s.meta.getInstance(ctx, name)
}

// DropInstance removes DMS secrets.Store refs and instance metadata, keeping external DNS records.
func (s *Service) DropInstance(ctx context.Context, name string) error {
	tokens, err := s.meta.listTokens(ctx, name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, tok := range tokens {
		ref := domain.DmsTokenSecretRef(name, tok.ID)

		err = s.secrets.Delete(ctx, ref)

		if err != nil && !errors.Is(err, user_errors.ErrStorageNotFound) && !errors.Is(err, user_errors.ErrSecretNotFound) {
			return rerrors.Wrap(err, "error deleting dms token")
		}
	}

	_, err = s.meta.deleteInstance(ctx, name)
	if err != nil {
		return rerrors.Wrap(err, "error deleting dms metadata")
	}

	err = s.services.Delete(ctx, name)
	if err != nil {
		return rerrors.Wrap(err, "error deleting dms service")
	}

	return nil
}

func (s *Service) PingToken(ctx context.Context, engineType, tokenValue string) ([]domain.DmsZone, error) {
	if strings.TrimSpace(tokenValue) == "" {
		return nil, rerrors.Wrap(user_errors.ErrDmsTokenRequired)
	}

	eng, err := s.registry.Get(engineType)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	zones, err := eng.ValidateToken(ctx, tokenValue)
	if err != nil {
		return nil, rerrors.Wrap(err, "error validating dms token")
	}

	return zones, nil
}

// AddToken validates the token via the instance's Engine, stores it in secrets.Store,
// and associates discovered zones with the token.
func (s *Service) AddToken(
	ctx context.Context,
	instanceName, engineType, tokenValue, label string,
) (domain.DmsTokenMeta, []domain.DmsZone, error) {
	inst, err := s.meta.getInstance(ctx, instanceName)
	if err != nil {
		return domain.DmsTokenMeta{}, nil, rerrors.Wrap(err)
	}

	if engineType == "" {
		engineType = inst.EngineType
	}

	eng, err := s.registry.Get(engineType)
	if err != nil {
		return domain.DmsTokenMeta{}, nil, rerrors.Wrap(err)
	}

	zones, err := eng.ValidateToken(ctx, tokenValue)
	if err != nil {
		return domain.DmsTokenMeta{}, nil, rerrors.Wrap(err, "error validating dms token")
	}

	tokenID, err := newTokenID()
	if err != nil {
		return domain.DmsTokenMeta{}, nil, rerrors.Wrap(err)
	}

	ref := domain.DmsTokenSecretRef(instanceName, tokenID)

	err = s.secrets.Put(ctx, ref, tokenValue)
	if err != nil {
		return domain.DmsTokenMeta{}, nil, rerrors.Wrap(err, "error storing dms token")
	}

	meta := domain.DmsTokenMeta{
		ID:            tokenID,
		SecretRef:     ref.String(),
		MaskedPreview: maskToken(tokenValue),
		Label:         label,
		CreatedAt:     time.Now().UTC(),
	}

	err = s.meta.addTokenAndZones(ctx, instanceName, meta, zones)
	if err != nil {
		_ = s.secrets.Delete(ctx, ref)

		return domain.DmsTokenMeta{}, nil, rerrors.Wrap(err)
	}

	for i := range zones {
		zones[i].TokenID = tokenID
	}

	return meta, zones, nil
}

// ListTokens returns masked token metadata only — never plaintext.
func (s *Service) ListTokens(ctx context.Context, instanceName string) ([]domain.DmsTokenMeta, error) {
	return s.meta.listTokens(ctx, instanceName)
}

// DeleteToken removes a token's metadata, zone bindings, and secrets.Store entry.
func (s *Service) DeleteToken(ctx context.Context, instanceName, tokenID string) error {
	_, err := s.meta.deleteToken(ctx, instanceName, tokenID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	ref := domain.DmsTokenSecretRef(instanceName, tokenID)

	err = s.secrets.Delete(ctx, ref)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

// GetTokenCredentials is the explicit single-token plaintext resolution method.
func (s *Service) GetTokenCredentials(ctx context.Context, instanceName, tokenID string) (string, error) {
	_, err := s.meta.getInstance(ctx, instanceName)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	ref := domain.DmsTokenSecretRef(instanceName, tokenID)

	result, err := s.secrets.Get(ctx, ref)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return result, nil
}

// ListZones returns all zones known to the DMS instance.
func (s *Service) ListZones(ctx context.Context, instanceName string) ([]domain.DmsZone, error) {
	return s.meta.listZones(ctx, instanceName)
}

// ListRecords lists DNS records for a zone using its owning token.
func (s *Service) ListRecords(ctx context.Context, instanceName, zoneID string) ([]domain.DnsRecord, error) {
	eng, token, err := s.resolveZoneEngineAndToken(ctx, instanceName, zoneID)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result, err := eng.ListRecords(ctx, token, zoneID)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return result, nil
}

// CreateRecord creates a DNS record in a zone.
func (s *Service) CreateRecord(
	ctx context.Context,
	instanceName string,
	rec domain.DnsRecord,
) (domain.DnsRecord, error) {
	eng, token, err := s.resolveZoneEngineAndToken(ctx, instanceName, rec.ZoneID)
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	result, err := eng.CreateRecord(ctx, token, rec)
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	return result, nil
}

// UpdateRecord updates a DNS record in a zone.
func (s *Service) UpdateRecord(
	ctx context.Context,
	instanceName string,
	rec domain.DnsRecord,
) (domain.DnsRecord, error) {
	eng, token, err := s.resolveZoneEngineAndToken(ctx, instanceName, rec.ZoneID)
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	result, err := eng.UpdateRecord(ctx, token, rec)
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	return result, nil
}

// DeleteRecord deletes a DNS record in a zone.
func (s *Service) DeleteRecord(ctx context.Context, instanceName, zoneID, recordID string) error {
	eng, token, err := s.resolveZoneEngineAndToken(ctx, instanceName, zoneID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = eng.DeleteRecord(ctx, token, zoneID, recordID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

// AssignDomain creates or updates an A record pointing to targetIP.
func (s *Service) AssignDomain(
	ctx context.Context,
	instanceName, zoneID, name, targetIP string,
	proxied bool,
) (domain.DnsRecord, error) {
	eng, token, err := s.resolveZoneEngineAndToken(ctx, instanceName, zoneID)
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	result, err := eng.AssignRecord(ctx, token, zoneID, name, targetIP, proxied)
	if err != nil {
		return domain.DnsRecord{}, rerrors.Wrap(err)
	}

	return result, nil
}

func (s *Service) resolveZoneEngineAndToken(ctx context.Context, instanceName, zoneID string) (Engine, string, error) {
	inst, err := s.meta.getInstance(ctx, instanceName)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	eng, err := s.registry.Get(inst.EngineType)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	tokenID, err := s.meta.getZoneTokenID(ctx, instanceName, zoneID)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	ref := domain.DmsTokenSecretRef(instanceName, tokenID)

	token, err := s.secrets.Get(ctx, ref)
	if err != nil {
		return nil, "", rerrors.Wrap(err, "error resolving zone token")
	}

	return eng, token, nil
}

func newTokenID() (string, error) {
	var b [8]byte

	_, err := rand.Read(b[:])
	if err != nil {
		return "", rerrors.Wrap(err, "error generating token id")
	}

	return "tok-" + hex.EncodeToString(b[:]), nil
}

func maskToken(token string) string {
	const maskLength = 4

	if len(token) <= maskLength {
		return "****"
	}

	return "****" + token[len(token)-maskLength:]
}
