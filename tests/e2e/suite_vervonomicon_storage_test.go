//go:build e2e_full

package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/storage/postgres"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/services_queries"
)

func TestVervonomiconStoragePostgres(t *testing.T) {
	t.Parallel()

	address := startVcnClusterStoragePostgres(t)
	dsn := vcnStorageDsn(address, "postgres")
	db := openPostgresViaDind(t, dsn, dindDialIp)
	require.Eventually(t, func() bool {
		return db.PingContext(t.Context()) == nil
	}, 30*time.Second, 250*time.Millisecond)

	migrations := os.DirFS(filepath.Join(repoRoot(t), "migrations"))
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	require.NoError(t, err)
	_, err = migrator.Up(t.Context())
	require.NoError(t, err)

	storage := postgres.New(db, dsn)
	err = storage.Services().UpsertService(t.Context(), "service", "service")
	require.NoError(t, err)
	store := storage.Vervonomicons()
	files, err := store.Get(t.Context(), "service")
	require.NoError(t, err)
	require.Nil(t, files)

	original := map[string][]byte{"vervonomicon.yaml": []byte("version: '1'\n")}
	err = store.Put(t.Context(), "service", original)
	require.NoError(t, err)
	store = postgres.New(db, dsn).Vervonomicons()
	files, err = store.Get(t.Context(), "service")
	require.NoError(t, err)
	require.Equal(t, original, files)

	updated := map[string][]byte{"deployment.yaml": []byte("app: {}\n")}
	err = store.Put(t.Context(), "service", updated)
	require.NoError(t, err)
	files, err = store.Get(t.Context(), "service")
	require.NoError(t, err)
	require.Equal(t, updated, files)
	files, err = store.Get(t.Context(), "other")
	require.NoError(t, err)
	require.Nil(t, files)

	err = storage.Services().Delete(t.Context(), "service")
	require.NoError(t, err)
	files, err = store.Get(t.Context(), "service")
	require.NoError(t, err)
	require.Nil(t, files)

	err = storage.Services().UpsertService(t.Context(), "adopted", "adopted")
	require.NoError(t, err)
	err = store.Put(t.Context(), "adopted", original)
	require.NoError(t, err)
	queries := services_queries.New(db)
	row, err := queries.GetByName(t.Context(), "adopted")
	require.NoError(t, err)
	params := services_queries.DeleteAdoptedServiceParams{ID: row.ID + 1, Name: "adopted"}
	count, err := queries.DeleteAdoptedService(t.Context(), params)
	require.NoError(t, err)
	require.Zero(t, count)
	files, err = store.Get(t.Context(), "adopted")
	require.NoError(t, err)
	require.Equal(t, original, files)
	params.ID = row.ID
	count, err = queries.DeleteAdoptedService(t.Context(), params)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	files, err = store.Get(t.Context(), "adopted")
	require.NoError(t, err)
	require.Nil(t, files)

}
