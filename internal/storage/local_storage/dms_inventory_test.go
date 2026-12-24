package local_storage

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
)

func Test_NonContainerInventory_Restart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "state.json")
	first := newServicesStorage(nil)

	first.vervonomicons = newVervonomiconStorage(path)

	err := first.UpsertService(ctx, "dms", "My DMS")
	require.NoError(t, err)

	second := newServicesStorage(nil)

	second.vervonomicons = newVervonomiconStorage(path)

	svc, err := second.GetByName(ctx, "dms")
	require.NoError(t, err)
	require.Equal(t, "My DMS", svc.DisplayName)
	require.Equal(t, "dms", svc.Name)

	req := domain.ListServicesReq{}
	list, err := second.List(ctx, req)
	require.NoError(t, err)
	require.Len(t, list.Services, 1)
	require.Equal(t, "dms", list.Services[0].Name)
	require.Equal(t, "My DMS", list.Services[0].DisplayName)

	err = second.Delete(ctx, "dms")
	require.NoError(t, err)

	third := newServicesStorage(nil)

	third.vervonomicons = newVervonomiconStorage(path)
	_, err = third.GetByName(ctx, "dms")
	require.Error(t, err)
}
