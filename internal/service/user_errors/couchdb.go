package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrCouchdbPreservation = rerrors.NewUserError(
		"CouchDB registration does not support changing container settings", codes.InvalidArgument,
	)
	ErrCouchdbRequestRequired = rerrors.NewUserError(
		"CouchDB request and instance name are required", codes.InvalidArgument,
	)
	ErrCouchdbCredentialsRequired = rerrors.NewUserError("CouchDB admin credentials are required", codes.InvalidArgument)
)
