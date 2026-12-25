package container_manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func TestPreviewPattern_ResolvesCouchdbFromRegisterRequest(t *testing.T) {
	t.Parallel()

	req := &velez_api.PreviewRegisterContainer_Request{
		RegisterRequest: &velez_api.RegisterContainer_Request{
			Pattern: &velez_api.RegisterContainer_Request_Couchdb{
				Couchdb: &velez_api.RegisterContainer_Request_CouchdbPattern{InstanceName: "obsidian-couchdb"},
			},
		},
	}

	require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_COUCHDB, previewPattern(req))
}
