package dindsupport

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.vervstack.ru/Velez/internal/service/secrets"
	storagesecrets "go.vervstack.ru/Velez/internal/storage/secrets"
)

func Test_PKI_Store(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := secrets.NewForStorage(storagesecrets.NewFile(filepath.Join(t.TempDir(), "secrets.json")))
	first, err := PutOrLoadPKI(ctx, store, "test", nil, false)
	require.NoError(t, err)

	second, err := PutOrLoadPKI(ctx, store, "test", nil, false)
	require.NoError(t, err)
	require.Equal(t, first, second)

	rotated, err := PutOrLoadPKI(ctx, store, "test", nil, true)
	require.NoError(t, err)
	require.NotEqual(t, first.CACertPEM, rotated.CACertPEM)
}
