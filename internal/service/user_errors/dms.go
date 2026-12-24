package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrDmsNameRequired      = rerrors.NewUserError("dms instance name is required", codes.InvalidArgument)
	ErrDmsNameInvalid       = rerrors.NewUserError("dms instance name is invalid", codes.InvalidArgument)
	ErrDmsInstanceExists    = rerrors.NewUserError("dms instance already exists", codes.AlreadyExists)
	ErrDmsInstanceNotFound  = rerrors.NewUserError("dms instance not found", codes.NotFound)
	ErrDmsTokenNotFound     = rerrors.NewUserError("dms token not found", codes.NotFound)
	ErrDmsTokenRequired     = rerrors.New("dms token is required")
	ErrDmsEngineUnsupported = rerrors.NewUserError("dms engine is not supported", codes.InvalidArgument)
	ErrDmsTokenInvalid      = rerrors.NewUserError("dms token is invalid", codes.InvalidArgument)
	ErrDmsZoneNotFound      = rerrors.NewUserError("dms zone not found", codes.NotFound)
)
