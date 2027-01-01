package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrObservabilityConfigRequired = rerrors.NewUserError(
		"observability config is required", codes.InvalidArgument,
	)
	ErrObservabilityInvalidLink = rerrors.NewUserError(
		"observability link must reference a Velez service or provide an external URL", codes.InvalidArgument,
	)
	ErrObservabilityInvalidTemplate = rerrors.NewUserError(
		"observability URL template must start with / or http:// or https://", codes.InvalidArgument,
	)
	ErrObservabilityServiceKeyRequired = rerrors.NewUserError(
		"service_key is required", codes.InvalidArgument,
	)
	ErrObservabilityTargetNotFound = rerrors.NewUserError(
		"linked observability target not found", codes.NotFound,
	)
	ErrObservabilityPingFailed = rerrors.NewUserError(
		"observability target did not respond successfully", codes.Unavailable,
	)
	ErrObservabilityUnimplemented = rerrors.NewUserError(
		"observability component is not implemented yet", codes.Unimplemented,
	)
	ErrObservabilityPostgresRequired = rerrors.NewUserError(
		"postgres_service_name is required", codes.InvalidArgument,
	)
)
