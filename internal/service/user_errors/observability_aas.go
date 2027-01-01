package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrObservabilityInstanceRequestRequired = rerrors.NewUserError(
		"observability instance request and name are required", codes.InvalidArgument,
	)
	ErrObservabilityInstanceNotFound = rerrors.NewUserError(
		"observability instance not found", codes.NotFound,
	)
	ErrObservabilityInstanceAlreadyExists = rerrors.NewUserError(
		"observability instance already exists", codes.AlreadyExists,
	)
	ErrGrafanaAdminPasswordNotFound = rerrors.NewUserError(
		"Grafana admin password is not available in secrets storage or container env", codes.FailedPrecondition,
	)
	ErrObservabilityInstanceNotReady = rerrors.NewUserError(
		"observability instance did not become ready before timeout", codes.DeadlineExceeded,
	)
	ErrGrafanaProvisioningNotLoaded = rerrors.NewUserError(
		"Grafana datasources or dashboards were not provisioned before timeout", codes.DeadlineExceeded,
	)
	ErrObservabilityTaskPayloadInvalid = rerrors.NewUserError(
		"observability task payload is invalid", codes.InvalidArgument,
	)
)
