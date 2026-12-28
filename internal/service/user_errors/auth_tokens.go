package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrAuthTokenInvalid = rerrors.New("invalid auth token", codes.PermissionDenied)

	ErrAuthTokenForbidden = rerrors.New("auth token is not allowed to call this method", codes.PermissionDenied)

	ErrAuthTokenNotFound = rerrors.New("auth token not found", codes.NotFound)

	ErrAuthTokenEmptyName = rerrors.New("token name is required", codes.InvalidArgument)

	ErrAuthTokenNoMethods = rerrors.New("at least one allowed RPC method is required", codes.InvalidArgument)

	ErrAuthTokenUnknownMethod = rerrors.New("unknown RPC method in token permissions", codes.InvalidArgument)
)
