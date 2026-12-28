package middleware

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"

	"go.vervstack.ru/Velez/internal/service/authtokens"
	"go.vervstack.ru/Velez/internal/service/secrets"
	storagesecrets "go.vervstack.ru/Velez/internal/storage/secrets"
)

func Test_CheckIncomingAuth_ScopedAndMaster(t *testing.T) {
	t.Parallel()

	backend := storagesecrets.NewFile(filepath.Join(t.TempDir(), "secrets.json"))
	svc := authtokens.NewService(secrets.NewForStorage(backend))
	ctx := context.Background()

	allowedMethod := "/velez_api.VelezAPI/ListSmerds"
	plain, _, err := svc.Issue(ctx, "agent", []string{allowedMethod})
	require.NoError(t, err)

	masterValidator := func(k string) bool { return k == "master" }

	masterCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(AuthHeader, "master"))
	code, _ := checkIncomingAuth(masterCtx, masterValidator, svc.Authorize, "/velez_api.VelezAPI/CreateSmerd")
	require.Equal(t, codes.OK, code)

	tokenCtx := metadata.NewIncomingContext(ctx, metadata.Pairs(AuthHeader, plain))

	code, _ = checkIncomingAuth(tokenCtx, masterValidator, svc.Authorize, allowedMethod)
	require.Equal(t, codes.OK, code)

	code, _ = checkIncomingAuth(tokenCtx, masterValidator, svc.Authorize, "/velez_api.VelezAPI/CreateSmerd")
	require.Equal(t, codes.PermissionDenied, code)

	emptyCtx := metadata.NewIncomingContext(ctx, metadata.Pairs())

	code, _ = checkIncomingAuth(emptyCtx, masterValidator, svc.Authorize, allowedMethod)
	require.Equal(t, codes.PermissionDenied, code)
}
