package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrGarageAdminTokenRequired = rerrors.NewUserError("Garage admin token is required", codes.InvalidArgument)
	ErrGarageAdminTokenRejected = rerrors.NewUserError("Garage rejected the admin token", codes.Unauthenticated)
	ErrGarageAdminPermissions   = rerrors.NewUserError(
		"Garage admin token lacks required permissions", codes.FailedPrecondition)
	ErrGarageUnreachable = rerrors.NewUserError("Could not reach Garage", codes.FailedPrecondition)
	ErrGarageLayout      = rerrors.NewUserError(
		"Garage needs a healthy applied single-node layout", codes.FailedPrecondition)
	ErrGaragePreservation = rerrors.NewUserError(
		"Garage config or data cannot be preserved on replacement", codes.FailedPrecondition)
)
