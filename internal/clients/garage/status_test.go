package garage

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_StatusToError_RetainsHttpCodeAndCause(t *testing.T) {
	t.Parallel()

	err := statusToError(http.StatusNotFound)

	status := &StatusError{}

	require.ErrorAs(t, err, &status)
	require.Equal(t, http.StatusNotFound, status.Code)
	require.ErrorIs(t, err, ErrNotFound)
}
