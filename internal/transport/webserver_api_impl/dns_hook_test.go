package webserver_api_impl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/dms"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/cronjobs"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
	storageSecrets "go.vervstack.ru/Velez/internal/storage/secrets"
)

const (
	testChildZone = "child"
)

type hookEngine struct {
	records []domain.DnsRecord
	next    int
}

func (e *hookEngine) ValidateToken(context.Context, string) ([]domain.DmsZone, error) {
	return []domain.DmsZone{{ID: "parent", Name: "example.com"}, {ID: testChildZone, Name: "sub.example.com"}}, nil
}
func (e *hookEngine) ListZones(ctx context.Context, token string) ([]domain.DmsZone, error) {
	return e.ValidateToken(ctx, token)
}
func (e *hookEngine) ListRecords(_ context.Context, _, zone string) ([]domain.DnsRecord, error) {
	var out []domain.DnsRecord

	for _, r := range e.records {
		if r.ZoneID == zone {
			out = append(out, r)
		}
	}

	return out, nil
}
func (e *hookEngine) CreateRecord(_ context.Context, _ string, r domain.DnsRecord) (domain.DnsRecord, error) {
	e.next++

	r.ID = string(rune('a' + e.next))
	e.records = append(e.records, r)

	return r, nil
}
func (e *hookEngine) UpdateRecord(_ context.Context, _ string, r domain.DnsRecord) (domain.DnsRecord, error) {
	return r, nil
}
func (e *hookEngine) DeleteRecord(_ context.Context, _, _, id string) error {
	for i, r := range e.records {
		if r.ID == id {
			e.records = append(e.records[:i], e.records[i+1:]...)

			break
		}
	}

	return nil
}

type hookInventory struct{}

func (hookInventory) UpsertService(context.Context, string, string) error { return nil }
func (hookInventory) Delete(context.Context, string) error                { return nil }

func TestDnsHook(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg := config.Config{}

	cfg.Environment.LocalStatePath = filepath.Join(dir, "state.json")

	storage := local_storage.New(nil, nil, cfg)
	registry := dms.NewRegistry()
	engine := &hookEngine{}
	registry.Register("test", engine)

	secretStore := secrets.NewForStorage(storageSecrets.NewFile(filepath.Join(dir, "secrets.json")))
	inventory := hookInventory{}
	svc := dms.NewService(registry, secretStore, storage.Vervonomicons(), inventory)
	_, err := svc.CreateInstance(ctx, "dns", "test", "")
	require.NoError(t, err)

	_, _, err = svc.AddToken(ctx, "dns", "", "provider-token")
	require.NoError(t, err)

	store := cronjobs.NewDiskStore(filepath.Join(dir, "state.json"))
	cron := cronjobs.New(func() cronjobs.Store { return store }, nil, func() bool { return false })
	hash := sha256.Sum256([]byte("test-hook-token"))
	job := &pb.CronJob{Name: "ws-acme", ServiceName: "ws", Image: "certbot/certbot", Schedule: "17 3 * * *",
		Env: map[string]string{"VELEZ_DNS_HOOK_ENABLED": "1", "VELEZ_DNS_HOOK_TOKEN_SHA256": hex.EncodeToString(hash[:]),
			"VELEZ_DNS_ALLOWED_DOMAINS": "sub.example.com", "VELEZ_DNS_DMS_INSTANCE": "dns"}}

	err = cron.Upsert(ctx, job)
	require.NoError(t, err)

	handler := &dnsHook{dms: svc, cron: cron}
	call := func(auth, action, name, value string) int {
		body := `{"action":"` + action + `","domain":"` + name + `","validation":"` + value + `"}`
		request := httptest.NewRequestWithContext(
			ctx, http.MethodPost, "/api/webserver/acme/dns-hook", strings.NewReader(body),
		)
		request.Header.Set("Authorization", auth)

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		return response.Code
	}
	require.Equal(t, 401, call("", "present", "sub.example.com", "challenge"))
	require.Equal(t, 401, call("Bearer wrong", "present", "sub.example.com", "challenge"))

	job.IsDisabled = true
	err = cron.Upsert(ctx, job)
	require.NoError(t, err)
	require.Equal(t, 401, call("Bearer test-hook-token", "present", "sub.example.com", "challenge"))

	job.IsDisabled = false
	err = cron.Upsert(ctx, job)
	require.NoError(t, err)
	require.Equal(t, 400, call("Bearer test-hook-token", "present", "else.example.com", "challenge"))
	require.Equal(t, 400, call("Bearer test-hook-token", "present", "bad/name", "challenge"))
	require.Equal(t, 200, call("Bearer test-hook-token", "present", "sub.example.com.", "challenge"))
	require.Len(t, engine.records, 1)
	require.Equal(t, testChildZone, engine.records[0].ZoneID)
	require.Equal(t, "_acme-challenge.sub.example.com", engine.records[0].Name)
	require.EqualValues(t, 120, engine.records[0].TTL)
	require.False(t, engine.records[0].Proxied)
	require.Equal(t, 200, call("test-hook-token", "present", "sub.example.com", "challenge"))
	require.Len(t, engine.records, 1)

	other := domain.DnsRecord{ID: "other", ZoneID: testChildZone, Type: "TXT",
		Name: "_acme-challenge.sub.example.com", Content: "other"}
	address := domain.DnsRecord{ID: "a", ZoneID: testChildZone, Type: "A",
		Name: "_acme-challenge.sub.example.com", Content: "challenge"}

	engine.records = append(engine.records, other, address)

	engine.records[0].Name += "."

	engine.records[0].Content = `"challenge"`

	require.Equal(t, 200, call("Bearer test-hook-token", "cleanup", "sub.example.com", "challenge"))
	require.Len(t, engine.records, 2)
	require.Equal(t, "other", engine.records[0].ID)
	require.Equal(t, "a", engine.records[1].ID)

	deleteReq := &pb.DeleteCronJob_Request{ServiceName: "ws", Name: "ws-acme"}

	_, err = cron.DeleteCronJob(ctx, deleteReq)
	require.NoError(t, err)
	require.Equal(t, 401, call("Bearer test-hook-token", "present", "sub.example.com", "challenge"))
}
