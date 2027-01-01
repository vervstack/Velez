package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_PingTarget_HealthPathsAndNoMutation(t *testing.T) {
	t.Parallel()

	var gotPaths []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.Path)

		w.WriteHeader(http.StatusOK)

		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	p := NewPlugin(Deps{})

	cases := map[string]string{
		domain.ObservabilityEngineGrafana:         "/api/health",
		domain.ObservabilityEngineLoki:            "/ready",
		domain.ObservabilityEngineVictoriaMetrics: "/health",
		domain.ObservabilityEngineTempo:           "/ready",
		"":                                        "",
	}

	for kind, expectedPath := range cases {
		rawURL := srv.URL + "/"
		req := &velez_api.PingObservabilityTarget_Request{Url: rawURL, Kind: kind}

		resp, err := p.PingTarget(t.Context(), req)
		require.NoError(t, err)
		require.True(t, resp.GetOk(), "kind %s message %s", kind, resp.GetMessage())
		require.Equal(t, strings.TrimRight(rawURL, "/")+expectedPath, resp.GetCheckedUrl())
		require.Equal(t, rawURL, req.GetUrl(), "caller request URL must not be mutated")
	}

	// Bare host:port without scheme -> http:// prepended on copy.
	bareURL := strings.TrimPrefix(srv.URL, "http://")
	bareReq := &velez_api.PingObservabilityTarget_Request{Url: bareURL, Kind: domain.ObservabilityEngineGrafana}
	resp, err := p.PingTarget(t.Context(), bareReq)
	require.NoError(t, err)
	require.True(t, resp.GetOk())
	require.Equal(t, "http://"+bareURL+"/api/health", resp.GetCheckedUrl())
	require.Equal(t, bareURL, bareReq.GetUrl())
	require.NotEmpty(t, gotPaths)
}

func Test_PingTarget_NonOKAndUnreachableReturnInlineFalse(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)

		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()

	p := NewPlugin(Deps{})
	pingReq := &velez_api.PingObservabilityTarget_Request{
		Url: srv.URL, Kind: domain.ObservabilityEngineGrafana,
	}
	resp, err := p.PingTarget(t.Context(), pingReq)
	require.NoError(t, err)
	require.False(t, resp.GetOk())
	require.Contains(t, resp.GetMessage(), "500")
	srv.Close()

	downReq := &velez_api.PingObservabilityTarget_Request{
		Url: srv.URL, Kind: domain.ObservabilityEngineLoki,
	}

	resp, err = p.PingTarget(t.Context(), downReq)
	require.NoError(t, err)
	require.False(t, resp.GetOk())
	require.NotEmpty(t, resp.GetMessage())
}

func Test_PingTarget_InvalidURLRejected(t *testing.T) {
	t.Parallel()

	p := NewPlugin(Deps{})
	for _, raw := range []string{"", "http://"} {
		_, err := p.PingTarget(t.Context(), &velez_api.PingObservabilityTarget_Request{Url: raw})
		require.ErrorIs(t, err, user_errors.ErrObservabilityInvalidPingURL)
	}
}
