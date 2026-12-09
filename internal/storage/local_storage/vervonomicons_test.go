package local_storage

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVervonomiconCompareAndSet(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.json")
	store := newVervonomiconStorage(path)
	other := newVervonomiconStorage(path)
	ctx := t.Context()
	original := map[string][]byte{"index": []byte("original")}
	updated := map[string][]byte{"index": []byte("updated")}
	changed, err := store.CompareAndSet(ctx, "service", nil, original)
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, updated)
	require.NoError(t, err)
	require.False(t, changed)

	var (
		successes atomic.Int32
		group     sync.WaitGroup
	)

	for _, candidate := range []*vervonomiconStorage{store, other} {
		group.Add(1)

		go func() {
			defer group.Done()

			success, compareErr := candidate.CompareAndSet(ctx, "service", original, updated)
			if compareErr != nil {
				t.Errorf("compare and set: %v", compareErr)
			}

			if success {
				successes.Add(1)
			}
		}()
	}

	group.Wait()
	require.EqualValues(t, 1, successes.Load())

	got, err := store.Get(ctx, "service")
	require.NoError(t, err)
	require.Equal(t, updated, got)

	changed, err = store.CompareAndSet(ctx, "service", original, nil)
	require.NoError(t, err)
	require.False(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", updated, nil)
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, nil)
	require.NoError(t, err)
	require.True(t, changed)

	changed, err = store.CompareAndSet(ctx, "service", nil, original)
	require.NoError(t, err)
	require.True(t, changed)
}

const (
	testVervonomiconIndex = "vervonomicon.yaml"
)

func TestVervonomiconStoragePersistsAndIsolatesServices(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state.json")
	ctx := context.Background()
	store := newVervonomiconStorage(path)

	files, err := store.Get(ctx, "missing")
	require.NoError(t, err)
	require.Nil(t, files)

	original := map[string][]byte{testVervonomiconIndex: []byte("version: '1'\n")}

	err = store.Put(ctx, "../service", original)
	require.NoError(t, err)

	store = newVervonomiconStorage(path)
	files, err = store.Get(ctx, "../service")
	require.NoError(t, err)
	require.Equal(t, original, files)

	updated := map[string][]byte{"deployment.yaml": []byte("app: {}\n")}

	err = store.Put(ctx, "../service", updated)
	require.NoError(t, err)

	files, err = store.Get(ctx, "../service")
	require.NoError(t, err)
	require.Equal(t, updated, files)

	files, err = store.Get(ctx, "service")
	require.NoError(t, err)
	require.Nil(t, files)
}

func TestVervonomiconStorageRequiresConfiguredStatePath(t *testing.T) {
	t.Parallel()

	store := newVervonomiconStorage("")
	files, err := store.Get(t.Context(), "service")
	require.NoError(t, err)
	require.Nil(t, files)

	err = store.Put(t.Context(), "service", map[string][]byte{testVervonomiconIndex: []byte("version: '1'")})
	require.ErrorContains(t, err, "local_state_path")
}

func TestServiceDeleteRemovesStoredVervonomicon(t *testing.T) {
	t.Parallel()

	store := newVervonomiconStorage(filepath.Join(t.TempDir(), "state.json"))
	services := newServicesStorage(nil)

	services.vervonomicons = store

	ctx := t.Context()
	files := map[string][]byte{testVervonomiconIndex: []byte("version: '1'\n")}

	err := store.Put(ctx, "service", files)
	require.NoError(t, err)

	err = store.Put(ctx, "other", files)
	require.NoError(t, err)

	err = services.Delete(ctx, "service")
	require.NoError(t, err)

	got, err := store.Get(ctx, "service")
	require.NoError(t, err)
	require.Nil(t, got)

	got, err = store.Get(ctx, "other")
	require.NoError(t, err)
	require.Equal(t, files, got)

	err = services.Delete(ctx, "service")
	require.NoError(t, err)
}
