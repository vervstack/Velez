package middleware

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// AuthHeader is a header containing auth token to talk to service.
// In order to perform REST call should preappend runtime.MetadataHeaderPrefix (e.g., "Grpc-Metadata-").
const (
	AuthHeader = "Authorization"
)

type ScopedAuthorizer func(ctx context.Context, token, fullMethod string) error

func GrpcIncomingInterceptor(keyValidator func(key string) bool) grpc.ServerOption {
	return GrpcUnaryAuthInterceptor(keyValidator, nil)
}

func GrpcScopedAuthInterceptors(keyValidator func(key string) bool, scoped ScopedAuthorizer) []grpc.ServerOption {
	opts := []grpc.ServerOption{
		GrpcUnaryAuthInterceptor(keyValidator, scoped),
		GrpcStreamAuthInterceptor(keyValidator, scoped),
	}

	return opts
}

func GrpcUnaryAuthInterceptor(keyValidator func(key string) bool, scoped ScopedAuthorizer) grpc.ServerOption {
	return grpc.ChainUnaryInterceptor(
		func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			code, msg := checkIncomingAuth(ctx, keyValidator, scoped, info.FullMethod)
			if code != codes.OK {
				return nil, status.Error(code, msg)
			}

			return handler(ctx, req)
		})
}

func GrpcStreamAuthInterceptor(keyValidator func(key string) bool, scoped ScopedAuthorizer) grpc.ServerOption {
	return grpc.ChainStreamInterceptor(
		func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			code, msg := checkIncomingAuth(ss.Context(), keyValidator, scoped, info.FullMethod)
			if code != codes.OK {
				return status.Error(code, msg)
			}

			return handler(srv, ss)
		})
}

func checkIncomingAuth(
	ctx context.Context,
	keyValidator func(key string) bool,
	scoped ScopedAuthorizer,
	fullMethod string,
) (codes.Code, string) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return codes.FailedPrecondition, "error unmarshalling metadata from context"
	}

	auth := md.Get(AuthHeader)
	if len(auth) == 0 {
		return codes.PermissionDenied, "no auth header"
	}

	if keyValidator(auth[0]) {
		return codes.OK, ""
	}

	if scoped == nil {
		return codes.PermissionDenied, "invalid auth header"
	}

	err := scoped(ctx, auth[0], fullMethod)
	if err != nil {
		if errors.Is(err, user_errors.ErrAuthTokenForbidden) {
			return codes.PermissionDenied, "method not allowed by token permissions"
		}

		return codes.PermissionDenied, "invalid auth header"
	}

	return codes.OK, ""
}
