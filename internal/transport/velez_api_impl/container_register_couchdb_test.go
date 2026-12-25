package velez_api_impl

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestValidateCouchdbPattern(t *testing.T) {
	t.Parallel()

	require.NoError(t, validateCouchdbPattern(&velez_api.RegisterContainer_Request_CouchdbPattern{
		InstanceName: "obsidian-couchdb",
	}))
	require.Error(t, validateCouchdbPattern(&velez_api.RegisterContainer_Request_CouchdbPattern{}))
	require.Error(t, validateCouchdbPattern(&velez_api.RegisterContainer_Request_CouchdbPattern{
		InstanceName: "INVALID NAME!",
	}))
}

func TestCouchdbBareName(t *testing.T) {
	t.Parallel()

	require.Equal(t, "obsidian-couchdb", couchdbBareName("couchdb_obsidian-couchdb"))
	require.Equal(t, "custom-couchdb", couchdbBareName("custom-couchdb"))
}
