package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrDaemonConfigNotMounted = rerrors.New(
		"daemon.json is not mounted into Velez", codes.FailedPrecondition)
	ErrDaemonConfigInvalidJSON = rerrors.New(
		"daemon.json content is not valid JSON", codes.InvalidArgument)
	ErrDaemonConfigRequiresContainer = rerrors.New(
		"daemon.json setup requires Velez to run inside a Docker container", codes.FailedPrecondition)
	ErrDaemonConfigRestartInProgress = rerrors.New(
		"another Velez restart or upgrade is in progress", codes.AlreadyExists)
)
