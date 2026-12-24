package dms

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	storagesecrets "go.vervstack.ru/Velez/internal/storage/secrets"
)

type memoryMetadata struct{ files map[string][]byte }

func (m *memoryMetadata) Get(_ context.Context, _ string) (map[string][]byte, error) {
	return m.files, nil
}
func (m *memoryMetadata) Put(_ context.Context, _ string, files map[string][]byte) error {
	m.files = files

	return nil
}
func (m *memoryMetadata) CompareAndSet(_ context.Context, _ string, _, replacement map[string][]byte) (bool, error) {
	m.files = replacement

	return true, nil
}

type inventory struct{ names map[string]string }

func (i *inventory) UpsertService(_ context.Context, name, displayName string) error {
	i.names[name] = displayName

	return nil
}

func (i *inventory) Delete(_ context.Context, name string) error {
	delete(i.names, name)

	return nil
}

const (
	testZoneID = "zone"
)

type testEngine struct{ token string }

func (e *testEngine) ValidateToken(_ context.Context, token string) ([]domain.DmsZone, error) {
	e.token = token

	return []domain.DmsZone{{ID: testZoneID, Name: "example.com"}}, nil
}
func (e *testEngine) ListZones(_ context.Context, token string) ([]domain.DmsZone, error) {
	e.token = token

	return nil, nil
}
func (e *testEngine) ListRecords(_ context.Context, token, _ string) ([]domain.DnsRecord, error) {
	e.token = token

	return nil, nil
}
func (e *testEngine) CreateRecord(_ context.Context, token string, rec domain.DnsRecord) (domain.DnsRecord, error) {
	e.token = token

	return rec, nil
}
func (e *testEngine) UpdateRecord(_ context.Context, token string, rec domain.DnsRecord) (domain.DnsRecord, error) {
	e.token = token

	return rec, nil
}
func (e *testEngine) DeleteRecord(_ context.Context, token, _, _ string) error {
	e.token = token

	return nil
}
func (e *testEngine) AssignRecord(_ context.Context, token, _, _, _ string, _ bool) (domain.DnsRecord, error) {
	e.token = token

	return domain.DnsRecord{}, nil
}

func Test_Service_PingToken(t *testing.T) {
	ctx := context.Background()
	meta := &memoryMetadata{}
	inv := &inventory{names: make(map[string]string)}
	secretPath := filepath.Join(t.TempDir(), "secrets.json")
	secretStore := secrets.NewForStorage(storagesecrets.NewFile(secretPath))
	registry := NewRegistry()
	engine := &testEngine{}
	registry.Register("test", engine)

	svc := NewService(registry, secretStore, meta, inv)

	zones, err := svc.PingToken(ctx, "test", "secret-token")
	require.NoError(t, err)

	want := []domain.DmsZone{{ID: testZoneID, Name: "example.com"}}
	require.Equal(t, want, zones)
	require.Equal(t, "secret-token", engine.token)
	require.Empty(t, meta.files)
	require.Empty(t, inv.names)

	_, err = os.Stat(secretPath)
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = svc.PingToken(ctx, "test", "  ")
	require.ErrorIs(t, err, user_errors.ErrDmsTokenRequired)

	_, err = svc.PingToken(ctx, "", "secret-token")
	require.ErrorIs(t, err, user_errors.ErrDmsEngineUnsupported)
}

func Test_Service_RestartAndDrop(t *testing.T) {
	ctx := context.Background()
	meta := &memoryMetadata{}
	inv := &inventory{names: make(map[string]string)}
	secretStore := secrets.NewForStorage(storagesecrets.NewFile(filepath.Join(t.TempDir(), "secrets.json")))
	registry := NewRegistry()
	engine := &testEngine{}
	registry.Register("test", engine)

	svc := NewService(registry, secretStore, meta, inv)
	instance, err := svc.CreateInstance(ctx, "dms", "test", "env")
	require.NoError(t, err)
	require.Equal(t, "dms", instance.ServiceKey)
	require.Equal(t, "env", instance.Environment)
	require.False(t, instance.CreatedAt.IsZero())
	require.Equal(t, "dms", inv.names["dms"])

	token, _, err := svc.AddToken(ctx, "dms", "", "secret-token", "label")
	require.NoError(t, err)
	require.NotContains(t, string(meta.files[metadataFile]), "secret-token")

	tokens, err := svc.ListTokens(ctx, "dms")
	require.NoError(t, err)
	require.Equal(t, "****oken", tokens[0].MaskedPreview)

	credentials, err := svc.GetTokenCredentials(ctx, "dms", token.ID)
	require.NoError(t, err)
	require.Equal(t, "secret-token", credentials)

	record := domain.DnsRecord{ZoneID: testZoneID}

	_, err = svc.CreateRecord(ctx, "dms", record)
	require.NoError(t, err)
	require.Equal(t, "secret-token", engine.token)

	engine.token = ""
	_, err = svc.AssignDomain(ctx, "dms", testZoneID, "www", "127.0.0.1", false)
	require.NoError(t, err)
	require.Equal(t, "secret-token", engine.token)

	svc = NewService(registry, secretStore, meta, inv)

	instances, err := svc.ListInstances(ctx)
	require.NoError(t, err)
	require.Equal(t, []domain.DmsInstance{instance}, instances)

	tokens, err = svc.ListTokens(ctx, "dms")
	require.NoError(t, err)
	require.Equal(t, token, tokens[0])

	zones, err := svc.ListZones(ctx, "dms")
	require.NoError(t, err)
	require.Equal(t, token.ID, zones[0].TokenID)

	err = svc.DropInstance(ctx, "dms")
	require.NoError(t, err)

	_, err = secretStore.Get(ctx, domain.DmsTokenSecretRef("dms", token.ID))
	require.Error(t, err)

	instances, err = svc.ListInstances(ctx)
	require.NoError(t, err)
	require.Empty(t, instances)
	require.Empty(t, inv.names)
}
