package registryaas

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_CreateRegistryInstance_RejectsInvalidInstanceNameBeforeAnyWork(t *testing.T) {
	svc := New(nil, nil, nil, nil, nil, nil)

	err := svc.CreateRegistryInstance(t.Context(), domain.CreateRegistryInstanceReq{Name: "Bad Name"})

	require.ErrorIs(t, err, user_errors.ErrInvalidInstanceName)
}

func Test_CreateRegistryInstance_RejectsOffBeforeEnqueueWithoutSharedNetwork(t *testing.T) {
	t.Parallel()

	runtimes := container_runtime.NewResolver(nil, "tcp://docker:2375", nil, nil)
	svc := New(nil, nil, nil, nil, nil, runtimes)
	req := domain.CreateRegistryInstanceReq{Name: "private-registry", IsPortPublished: proto.Bool(false)}

	err := svc.CreateRegistryInstance(t.Context(), req)
	require.ErrorIs(t, err, user_errors.ErrRegistryPortRequired)
}

func Test_CreateRegistryInstance_RejectsExplicitPortWhenPublishingIsOff(t *testing.T) {
	t.Parallel()

	svc := New(nil, nil, nil, nil, nil, nil)
	req := domain.CreateRegistryInstanceReq{
		Name:            "private-registry",
		IsPortPublished: proto.Bool(false),
		ExposeToPort:    5000,
	}

	err := svc.CreateRegistryInstance(t.Context(), req)
	require.ErrorIs(t, err, user_errors.ErrPublishPortDisabled)
}
