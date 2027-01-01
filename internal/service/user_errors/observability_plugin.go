package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrObservabilityStorageUnavailable = rerrors.NewUserError(
		"observability storage is unavailable on this backend", codes.Unavailable,
	)
	ErrObservabilityJobsEngineUnavailable = rerrors.NewUserError(
		"jobs engine is unavailable to apply observability settings", codes.Unavailable,
	)
	ErrObservabilityInvalidPingURL = rerrors.NewUserError(
		"ping url must be a valid http:// or https:// address", codes.InvalidArgument,
	)
	ErrObservabilityAlloyApply = rerrors.NewUserError(
		"failed to apply Velez Alloy collector configuration", codes.Internal,
	)
	ErrObservabilityExporterFailed = rerrors.NewUserError(
		"failed to manage postgres metrics exporter", codes.Internal,
	)
)
