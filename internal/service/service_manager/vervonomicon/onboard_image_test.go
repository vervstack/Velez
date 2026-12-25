package vervonomicon

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_onboardImage(t *testing.T) {
	got, err := onboardImage("couchdb:latest", "", "")
	require.NoError(t, err)
	require.Equal(t, "couchdb:latest", got)

	got, err = onboardImage("couchdb:latest", "registry.local/couchdb", "3.4.0")
	require.NoError(t, err)
	require.Equal(t, "registry.local/couchdb:3.4.0", got)

	got, err = onboardImage("couchdb:latest", "couchdb:3.4", "")
	require.NoError(t, err)
	require.Equal(t, "couchdb:3.4", got)
}
