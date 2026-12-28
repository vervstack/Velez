package authtokens_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/authtokens"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	storagesecrets "go.vervstack.ru/Velez/internal/storage/secrets"
)

func newFileStore(t *testing.T, dir string) secrets.Store {
	t.Helper()

	backend := storagesecrets.NewFile(filepath.Join(dir, "secrets.json"))
	store := secrets.NewForStorage(backend)

	return store
}

func Test_Service_LifecycleAndRestartRecovery(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ctx := context.Background()
	store := newFileStore(t, dir)
	svc1 := authtokens.NewService(store)

	allowed := []string{"/velez_api.VelezAPI/ListSmerds"}
	plain, info, err := svc1.Issue(ctx, "verv-agent", allowed)
	require.NoError(t, err)
	require.NotEmpty(t, plain)
	require.Equal(t, "verv-agent", info.GetName())
	require.Len(t, info.GetAllowedMethods(), 1)

	rawFile, err := os.ReadFile(filepath.Join(dir, "secrets.json"))
	require.NoError(t, err)
	require.NotContains(t, string(rawFile), plain, "plaintext token must never be persisted")

	restarted := authtokens.NewService(newFileStore(t, dir))

	infos, err := restarted.List(ctx)
	require.NoError(t, err)
	require.Len(t, infos, 1)
	require.Equal(t, info.GetId(), infos[0].GetId())
	require.Equal(t, "verv-agent", infos[0].GetName())
	require.NotEmpty(t, infos[0].GetTokenPrefix())

	require.NoError(t, restarted.Authorize(ctx, plain, "/velez_api.VelezAPI/ListSmerds"))

	err = restarted.Authorize(ctx, plain, "/velez_api.VelezAPI/CreateSmerd")
	require.ErrorIs(t, err, user_errors.ErrAuthTokenForbidden)

	err = restarted.Authorize(ctx, "vlt_wrong", "/velez_api.VelezAPI/ListSmerds")
	require.ErrorIs(t, err, user_errors.ErrAuthTokenInvalid)

	require.NoError(t, restarted.Revoke(ctx, info.GetId()))

	err = restarted.Authorize(ctx, plain, "/velez_api.VelezAPI/ListSmerds")
	require.ErrorIs(t, err, user_errors.ErrAuthTokenInvalid)

	afterRestart := authtokens.NewService(newFileStore(t, dir))

	err = afterRestart.Revoke(ctx, "nonexistent")
	require.ErrorIs(t, err, user_errors.ErrAuthTokenNotFound)
}

func Test_Catalog_ClassifiesGroupsAndMethods(t *testing.T) {
	t.Parallel()

	var velezGroup *pb.AuthRpcGroup

	for _, g := range authtokens.Catalog() {
		if g.GetFullName() == "velez_api.VelezAPI" {
			velezGroup = g
		}
	}

	require.NotNil(t, velezGroup)

	kinds := make(map[string]pb.AuthRpcKind)
	for _, m := range velezGroup.GetMethods() {
		kinds[m.GetName()] = m.GetKind()
	}

	require.Equal(t, pb.AuthRpcKind_AUTH_RPC_KIND_READ_ONLY, kinds["ListSmerds"])
	require.Equal(t, pb.AuthRpcKind_AUTH_RPC_KIND_DELETE, kinds["DropSmerd"])
	require.Equal(t, pb.AuthRpcKind_AUTH_RPC_KIND_READ_WRITE, kinds["CreateSmerd"])
}
