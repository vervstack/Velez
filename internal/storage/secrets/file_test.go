package secrets_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/secrets"
)

func TestFileStorage_PersistenceAndPermissions(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "secrets.json")

	s1 := secrets.NewFile(path)

	ref1 := domain.DmsTokenSecretRef("cf-main", "tok-1")
	ref2 := domain.DmsTokenSecretRef("cf-main", "tok-2")

	require.NoError(t, s1.PutSecret(ctx, ref1, "super-secret-1"))
	require.NoError(t, s1.PutSecret(ctx, ref2, "super-secret-2"))

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// Simulate restart with a brand-new NewFile instance on the same path.
	s2 := secrets.NewFile(path)

	got1, err := s2.GetSecret(ctx, ref1)
	require.NoError(t, err)
	require.Equal(t, "super-secret-1", got1)

	refs, err := s2.ListSecretRefs(ctx, domain.DmsSecretScope, "cf-main")
	require.NoError(t, err)
	require.Equal(t, []domain.SecretRef{ref1, ref2}, refs)

	require.NoError(t, s2.DeleteSecret(ctx, ref1))

	_, err = s2.GetSecret(ctx, ref1)
	require.ErrorIs(t, err, user_errors.ErrStorageNotFound)
}
