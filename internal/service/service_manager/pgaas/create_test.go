package pgaas

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func Test_CreatePgInstance_RejectsInvalidNameBeforeAnyWork(t *testing.T) {
	svc := New(nil, nil, nil, nil, nil, nil)

	req := domain.CreatePgInstanceReq{Name: "Bad Name!"}

	err := svc.CreatePgInstance(t.Context(), req)
	require.ErrorIs(t, err, user_errors.ErrInvalidInstanceName)
}

func Test_CreatePgInstance_RejectsExplicitPortWhenPublishingIsOff(t *testing.T) {
	t.Parallel()

	svc := New(nil, nil, nil, nil, nil, nil)
	req := domain.CreatePgInstanceReq{
		Name:            "private-db",
		IsPortPublished: proto.Bool(false),
		ExposeToPort:    5432,
	}

	err := svc.CreatePgInstance(t.Context(), req)
	require.ErrorIs(t, err, user_errors.ErrPublishPortDisabled)
}
