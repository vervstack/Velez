package cloudflare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func clientHTTPHandler(t *testing.T) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("Accept") != "application/json" {
			t.Errorf("missing headers")
		}

		switch {
		case r.URL.Path == "/zones":
			if r.URL.Query().Get("per_page") != "50" {
				t.Error("incorrect page size")
			}

			page := r.URL.Query().Get("page")

			_, _ = fmt.Fprintf(
				w,
				`{"success":true,"result":[{"id":"%s","name":"example.com"}],"result_info":{"total_pages":2}}`,
				page,
			)
		case r.URL.Path == "/user/tokens/verify":
			_, _ = fmt.Fprint(w, `{"success":true,"result":{"id":"t","status":"active"}}`)
		case r.URL.Path == "/zones/z/dns_records" && r.Method == http.MethodGet:
			if r.URL.Query().Get("type") != "A" ||
				r.URL.Query().Get("name") != "www.example.com" ||
				r.URL.Query().Get("per_page") != "100" {
				t.Error("incorrect filters")
			}

			_, _ = fmt.Fprint(w, `{"success":true,"result":[{"id":"r","zone_id":"z","type":"A","ttl":1}]}`)
		case strings.HasPrefix(r.URL.Path, "/zones/z/dns_records") &&
			(r.Method == http.MethodPost || r.Method == http.MethodPut):
			if r.Header.Get("Content-Type") != "application/json" {
				t.Error("missing content type")
			}

			var body recordBody

			err := json.NewDecoder(r.Body).Decode(&body)

			if err != nil || body.TTL != 1 || body.Content != "1.2.3.4" {
				t.Errorf("bad body: %+v %v", body, err)
			}

			_, _ = fmt.Fprint(
				w,
				`{"success":true,"result":{"id":"r","zone_id":"z","type":"A","name":"www","content":"1.2.3.4",`+
					`"ttl":1,"proxied":true}}`,
			)
		case r.URL.Path == "/zones/z/dns_records/r" && r.Method == http.MethodDelete:
			_, _ = fmt.Fprint(w, `{"success":true,"result":{"id":"r"}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func TestClientHTTP(t *testing.T) {
	handler := clientHTTPHandler(t)
	server := httptest.NewServer(handler)

	defer server.Close()

	client := NewClient(server.URL, server.Client())
	ctx := context.Background()

	_, err := client.VerifyToken(ctx, "secret")
	if err != nil {
		t.Fatal(err)
	}

	zones, err := client.ListZones(ctx, "secret")
	if err != nil || len(zones) != 2 || zones[1].ID != "2" {
		t.Fatalf("zones: %+v %v", zones, err)
	}

	records, err := client.ListRecords(ctx, "secret", "z", "A", "www.example.com")
	if err != nil || len(records) != 1 || records[0].ID != "r" {
		t.Fatalf("records: %+v %v", records, err)
	}

	rec := Record{ID: "r", ZoneID: "z", Type: "A", Name: "www", Content: "1.2.3.4", Proxied: true}
	created, err := client.CreateRecord(ctx, "secret", rec)

	if err != nil || created.TTL != 1 || !created.Proxied {
		t.Fatalf("create: %+v %v", created, err)
	}

	_, err = client.UpdateRecord(ctx, "secret", rec)
	if err != nil {
		t.Fatal(err)
	}

	err = client.DeleteRecord(ctx, "secret", "z", "r")
	if err != nil {
		t.Fatal(err)
	}
}
func TestErrors(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/tokens/verify" {
			_, _ = fmt.Fprint(w, `{"success":true,"result":{"status":"disabled"}}`)

			return
		}

		w.WriteHeader(http.StatusForbidden)

		_, _ = fmt.Fprint(w, `{"success":false,"errors":[{"code":9109,"message":"denied secret"}]}`)
	})
	server := httptest.NewServer(handler)

	defer server.Close()

	client := NewClient(server.URL, server.Client())

	_, err := client.VerifyToken(context.Background(), "secret")
	if err == nil {
		t.Fatal("inactive token accepted")
	}

	_, err = client.ListZones(context.Background(), "secret")

	var apiErr *APIError

	if !errors.As(err, &apiErr) ||
		apiErr.StatusCode != http.StatusForbidden ||
		len(apiErr.Codes) != 1 ||
		apiErr.Codes[0] != 9109 ||
		!strings.Contains(err.Error(), "denied") ||
		strings.Contains(err.Error(), "secret") {
		t.Fatalf("error: %v", err)
	}
}
