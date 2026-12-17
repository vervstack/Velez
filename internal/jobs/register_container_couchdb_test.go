package jobs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_CouchdbMissingEnv(t *testing.T) {
	login := couchdbLogin{Username: "admin", Password: "secret"}
	env := map[string]string{"COUCHDB_USER": "admin"}

	missing := couchdbMissingEnv(env, login)

	require.Equal(t, map[string]string{"COUCHDB_PASSWORD": "secret"}, missing)
	require.Equal(t, "admin", env["COUCHDB_USER"])
}
