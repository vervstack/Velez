package auth_api_impl_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/middleware"
	"go.vervstack.ru/Velez/internal/service/authtokens"
	"go.vervstack.ru/Velez/internal/service/secrets"
	storagesecrets "go.vervstack.ru/Velez/internal/storage/secrets"
	"go.vervstack.ru/Velez/internal/transport/auth_api_impl"
)

func Test_AuthGateway_IssueAndScopedAccessOverHttp(t *testing.T) {
	t.Parallel()

	backend := storagesecrets.NewFile(filepath.Join(t.TempDir(), "secrets.json"))
	svc := authtokens.NewService(secrets.NewForStorage(backend))
	keyValidator := func(key string) bool { return key == "master-key" }

	lc := &net.ListenConfig{}
	grpcListener, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	grpcServer := grpc.NewServer(middleware.GrpcScopedAuthInterceptors(keyValidator, svc.Authorize)...)
	velez_api.RegisterAuthAPIServer(grpcServer, auth_api_impl.New(svc))

	go func() { _ = grpcServer.Serve(grpcListener) }()

	t.Cleanup(grpcServer.Stop)

	impl := auth_api_impl.New(svc)
	_, handler := impl.Gateway(context.Background(), grpcListener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	reqSnake := `{"name":"reader","allowed_methods":["/velez_api.AuthAPI/GetAuthCatalog"]}`
	catalogToken := issueViaHttp(t, httpServer.URL, "master-key", reqSnake)
	reqCamel := `{"name":"reader2","allowedMethods":["/velez_api.AuthAPI/GetAuthCatalog"]}`
	catalogTokenCamel := issueViaHttp(t, httpServer.URL, "master-key", reqCamel)
	require.NotEqual(t, catalogToken, catalogTokenCamel, "each login/issue must mint a new token")

	status, _ := doHttp(t, http.MethodGet, httpServer.URL+"/api/auth/catalog", catalogToken, "")
	require.Equal(t, http.StatusOK, status)

	status, _ = doHttp(t, http.MethodGet, httpServer.URL+"/api/auth/tokens/list", catalogToken, "")
	require.Equal(t, http.StatusForbidden, status)

	status, _ = doHttp(t, http.MethodGet, httpServer.URL+"/api/auth/tokens/list", "master-key", "")
	require.Equal(t, http.StatusOK, status)
}

func issueViaHttp(t *testing.T, baseUrl, auth, body string) string {
	t.Helper()

	status, respBody := doHttp(t, http.MethodPost, baseUrl+"/api/auth/tokens/issue", auth, body)
	require.Equal(t, http.StatusOK, status, respBody)
	require.Contains(t, string(respBody), `"token"`)
	require.Contains(t, string(respBody), "vlt_")

	var decoded struct {
		Token string `json:"token"`
	}

	require.NoError(t, json.Unmarshal(respBody, &decoded))
	require.NotEmpty(t, decoded.Token)

	return decoded.Token
}

func doHttp(t *testing.T, method, url, auth, body string) (int, []byte) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	require.NoError(t, err)

	if auth != "" {
		req.Header.Set("Grpc-Metadata-Authorization", auth)
	}

	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, raw
}
