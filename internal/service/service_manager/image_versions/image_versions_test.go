package image_versions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestListContainerImageVersions_ByImageRepository(t *testing.T) {
	t.Parallel()

	var (
		mu            sync.Mutex
		requestedPath string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" || r.URL.Path == "/v2" {
			w.WriteHeader(http.StatusOK)

			return
		}

		mu.Lock()

		requestedPath = r.URL.Path
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")

		body := map[string]any{"name": "org/app", "tags": []string{"v1.0.0", "latest", "v0.9.0"}}

		encodeErr := json.NewEncoder(w).Encode(body)
		if encodeErr != nil {
			t.Errorf("encode tags response: %v", encodeErr)
		}
	}))
	defer server.Close()

	host := strings.TrimPrefix(server.URL, "http://")
	svc := &ServiceImpl{}

	req := &velez_api.ListContainerImageVersions_Request{
		ContainerId: "ignored-container",
		Image:       host + "/org/app:v1.0.0",
	}
	resp, err := svc.ListContainerImageVersions(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, []string{"latest", "v0.9.0", "v1.0.0"}, resp.GetTags())

	mu.Lock()

	gotPath := requestedPath
	mu.Unlock()
	require.Equal(t, "/v2/org/app/tags/list", gotPath)
}

func TestListContainerImageVersions_InvalidImageReference(t *testing.T) {
	t.Parallel()

	svc := &ServiceImpl{}
	req := &velez_api.ListContainerImageVersions_Request{Image: "INVALID UPPER SPACE REF"}

	_, err := svc.ListContainerImageVersions(context.Background(), req)
	require.Error(t, err)
}
