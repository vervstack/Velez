package dms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.vervstack.ru/Velez/internal/clients/cloudflare"
	"go.vervstack.ru/Velez/internal/domain"
)

func cloudflareEngineHandler(t *testing.T, existing *bool) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/user/tokens/verify":
			_, _ = fmt.Fprint(w, `{"success":true,"result":{"status":"active"}}`)
		case r.URL.Path == "/zones":
			_, _ = fmt.Fprint(w, `{"success":true,"result":[{"id":"z","name":"example.com","account":{"id":"a"}}]}`)
		case r.URL.Path == "/zones/z/dns_records" && r.Method == http.MethodGet:
			if *existing && r.URL.Query().Get("name") == "install.example.com" {
				_, _ = fmt.Fprint(w, `{"success":true,"result":[{"id":"r","zone_id":"z","type":"A","name":"install.example.com"}]}`)
			} else {
				_, _ = fmt.Fprint(w, `{"success":true,"result":[]}`)
			}
		case r.Method == http.MethodPost || r.Method == http.MethodPut:
			if *existing && (r.Method != http.MethodPut || r.URL.Path != "/zones/z/dns_records/r") {
				t.Errorf("expected update, got %s %s", r.Method, r.URL.Path)
			}

			if !*existing && r.Method != http.MethodPost {
				t.Error("expected create")
			}

			var body cloudflare.Record

			err := json.NewDecoder(r.Body).Decode(&body)

			if err != nil || body.TTL != 1 || body.Content != "1.2.3.4" || !body.Proxied {
				t.Errorf("body: %+v %v", body, err)
			}

			_, _ = fmt.Fprint(
				w,
				`{"success":true,"result":{"id":"r","zone_id":"z","type":"A","name":"install.example.com","content":"1.2.3.4",`+
					`"ttl":1,"proxied":true}}`,
			)
		case r.Method == http.MethodDelete:
			_, _ = fmt.Fprint(w, `{"success":true,"result":{}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func TestCloudflareEngine(t *testing.T) {
	existing := false
	handler := cloudflareEngineHandler(t, &existing)
	server := httptest.NewServer(handler)

	defer server.Close()

	client := cloudflare.NewClient(server.URL, server.Client())
	engine := NewCloudflareEngine(client)
	ctx := context.Background()
	zones, err := engine.ValidateToken(ctx, "token")

	if err != nil || len(zones) != 1 || zones[0].Account != "a" || zones[0].TokenID != "" {
		t.Fatalf("zones: %+v %v", zones, err)
	}

	rec, err := engine.AssignRecord(ctx, "token", "z", "install", "1.2.3.4", true)
	if err != nil || rec.ID != "r" || rec.TTL != 1 {
		t.Fatalf("create: %+v %v", rec, err)
	}

	existing = true
	rec, err = engine.AssignRecord(ctx, "token", "z", "install", "1.2.3.4", true)

	if err != nil || rec.ID != "r" {
		t.Fatalf("update: %+v %v", rec, err)
	}

	records, err := engine.ListRecords(ctx, "token", "z")
	if err != nil || len(records) != 0 {
		t.Fatalf("list: %+v %v", records, err)
	}

	input := domain.DnsRecord{ID: "r", ZoneID: "z", Type: "A", Name: "install", Content: "1.2.3.4", Proxied: true}

	_, err = engine.UpdateRecord(ctx, "token", input)
	if err != nil {
		t.Fatal(err)
	}

	err = engine.DeleteRecord(ctx, "token", "z", "r")
	if err != nil {
		t.Fatal(err)
	}
}
