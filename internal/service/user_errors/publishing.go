package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrDeployWatchClosed    = rerrors.New("container deploy watch closed before reporting a terminal status")
	ErrPublishPortDisabled  = rerrors.NewUserError("Port must be empty when exposure is disabled", codes.InvalidArgument)
	ErrPublishPortInvalid   = rerrors.NewUserError("Enter a whole port from 1 to 65535", codes.InvalidArgument)
	ErrRegistryPortRequired = rerrors.NewUserError(
		"This runtime requires a published Registry port", codes.InvalidArgument,
	)
)

func ValidatePublishedPort(isPublished *bool, port *uint32) error {
	if port == nil || (isPublished == nil && *port == 0) {
		return nil
	}

	if isPublished != nil && !*isPublished {
		return rerrors.Wrap(ErrPublishPortDisabled)
	}

	const maxPort = 65535

	if *port == 0 || *port > maxPort {
		return rerrors.Wrap(ErrPublishPortInvalid)
	}

	return nil
}
