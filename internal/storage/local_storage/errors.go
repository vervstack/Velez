package local_storage

import (
	"go.redsock.ru/rerrors"
)

var (
	errAddressResolverNotBound = rerrors.New("container address resolver is not bound to the registries storage")
)
