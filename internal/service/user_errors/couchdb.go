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
	ErrCouchdbCredentialsRequired = rerrors.NewUserError(
		"CouchDB admin credentials are required", codes.InvalidArgument,
	)
	ErrCouchdbReplicationSourceRequired = rerrors.NewUserError(
		"source CouchDB URL is required", codes.InvalidArgument,
	)
	ErrCouchdbReplicationSourceInvalid = rerrors.NewUserError(
		"source CouchDB URL must be a valid http(s) base URL without embedded username or password", codes.InvalidArgument,
	)
	ErrCouchdbReplicationSourcePasswordRequired = rerrors.NewUserError(
		"source CouchDB password is required to set up replication", codes.InvalidArgument,
	)
	ErrCouchdbReplicationSourceUnavailable = rerrors.NewUserError(
		"cannot reach source CouchDB from the target container — check source URL and network", codes.FailedPrecondition,
	)
	ErrCouchdbReplicationSourceAuthFailed = rerrors.NewUserError(
		"source CouchDB rejected the provided username or password", codes.PermissionDenied,
	)
	ErrCouchdbReplicationSameInstance = rerrors.NewUserError(
		"source and target are the same CouchDB instance", codes.InvalidArgument,
	)
)
