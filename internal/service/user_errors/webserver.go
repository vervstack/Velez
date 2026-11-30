package user_errors

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/codes"
)

var (
	ErrWebServerAdoptionNotPending = rerrors.New("WebServer adoption is not pending", codes.FailedPrecondition)
	ErrWebServerNotFound           = rerrors.New("WebServer not found", codes.NotFound)
	ErrWebServerExists             = rerrors.New("a service with this name already exists", codes.AlreadyExists)
	ErrWebServerInvalidPort        = rerrors.New(
		"WebServer ports must be distinct and between 1 and 65535", codes.InvalidArgument)
	ErrWebServerInvalidName = rerrors.New(
		"WebServer name must be 2–32 letters, digits, underscores or hyphens, starting with a letter or digit",
		codes.InvalidArgument)
	ErrWebServerNotRunning = rerrors.New("the WebServer container is not running", codes.FailedPrecondition)
	ErrWebServerNotManaged = rerrors.New(
		"the WebServer container is not managed by Velez yet", codes.FailedPrecondition)
	ErrWebServerConfigInvalidName = rerrors.New(
		"config file name must be lowercase letters, digits, underscores or hyphens ending in .conf",
		codes.InvalidArgument)
	ErrWebServerConfigNotFound     = rerrors.New("config file not found", codes.NotFound)
	ErrWebServerConfigExists       = rerrors.New("a config file with this name already exists", codes.AlreadyExists)
	ErrWebServerBaseConfigReadOnly = rerrors.New("the base nginx.conf is read-only", codes.FailedPrecondition)
	ErrWebServerInvalidSaveMode    = rerrors.New("save mode must be validate or apply", codes.InvalidArgument)
)
