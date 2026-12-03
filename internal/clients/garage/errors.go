package garage

import (
	"go.redsock.ru/rerrors"
)

var (
	ErrNotFound   = rerrors.New("garage entity not found")
	ErrBadRequest = rerrors.New("garage rejected the request")
	ErrConflict   = rerrors.New("garage entity already exists")

	errUnexpectedStatus  = rerrors.New("garage returned an unexpected status")
	errBuildRequest      = rerrors.New("error building garage request")
	errDoRequest         = rerrors.New("error sending garage request")
	errDecodeResponse    = rerrors.New("error decoding garage response")
	errEncodeRequest     = rerrors.New("error encoding garage request")
	errContainerNotFound = rerrors.New("garage container not found")
)

// StatusError retains the HTTP status code while preserving the original error.
type StatusError struct {
	Code  int
	cause error
}

func (e *StatusError) Error() string { return e.cause.Error() }

//nolint:gocritic // Unwrap exposes the original cause.
func (e *StatusError) Unwrap() error { return e.cause }
