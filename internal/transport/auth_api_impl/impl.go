package auth_api_impl

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/authtokens"
)

type Impl struct {
	velez_api.UnimplementedAuthAPIServer

	tokens *authtokens.Service
}

func New(tokens *authtokens.Service) *Impl {
	return &Impl{tokens: tokens}
}

func (impl *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterAuthAPIServer(server, impl)
}

func (impl *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterAuthAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering auth grpc2http handler")
	}

	return "/api/auth/", mux
}

func (impl *Impl) GetAuthCatalog(
	_ context.Context,
	_ *velez_api.GetAuthCatalog_Request,
) (*velez_api.GetAuthCatalog_Response, error) {
	return &velez_api.GetAuthCatalog_Response{Groups: authtokens.Catalog()}, nil
}

func (impl *Impl) IssueToken(
	ctx context.Context,
	req *velez_api.IssueToken_Request,
) (*velez_api.IssueToken_Response, error) {
	plainToken, info, err := impl.tokens.Issue(ctx, req.GetName(), req.GetAllowedMethods())
	if err != nil {
		return nil, rerrors.Wrap(err, "error issuing token")
	}

	return &velez_api.IssueToken_Response{Token: plainToken, Info: info}, nil
}

func (impl *Impl) ListTokens(
	ctx context.Context,
	_ *velez_api.ListTokens_Request,
) (*velez_api.ListTokens_Response, error) {
	infos, err := impl.tokens.List(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing tokens")
	}

	return &velez_api.ListTokens_Response{Tokens: infos}, nil
}

func (impl *Impl) RevokeToken(
	ctx context.Context,
	req *velez_api.RevokeToken_Request,
) (*velez_api.RevokeToken_Response, error) {
	err := impl.tokens.Revoke(ctx, req.GetId())
	if err != nil {
		return nil, rerrors.Wrap(err, "error revoking token")
	}

	return &velez_api.RevokeToken_Response{}, nil
}
