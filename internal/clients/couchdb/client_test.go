package couchdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_Client_DatabasesAndAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		require.True(t, ok)
		require.Equal(t, "admin", user)
		require.Equal(t, "secret", password)

		switch r.URL.Path {
		case "/_session":
			_, _ = w.Write([]byte(`{"userCtx":{"name":"admin"}}`))
		case "/_all_dbs":
			_, _ = w.Write([]byte(`["_users","notes"]`))
		case "/notes":
			_, _ = w.Write([]byte(`{"db_name":"notes","doc_count":3,"sizes":{"file":42}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, "admin", "secret")
	err := client.Verify(context.Background())
	require.NoError(t, err)

	names, err := client.ListDatabases(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"notes"}, names)

	info, err := client.GetDatabaseInfo(context.Background(), "notes")
	require.NoError(t, err)
	require.Equal(t, uint64(3), info.DocCount)
	require.Equal(t, uint64(42), info.DiskSizeBytes)
}
