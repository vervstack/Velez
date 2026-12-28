package control_plane_api_impl

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/service/user_errors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service"
)

// fakeVervServices is a hand-written service.VervServicesService fake (no
// mocking library is used in this package - see enable_plugin_test.go). Only
// the environment methods are exercised; the rest satisfy the interface.
type fakeVervServices struct {
	service.VervServicesService

	listResp []domain.Environment
	listErr  error

	createResp domain.Environment
	createErr  error

	updateResp domain.Environment
	updateErr  error

	deleteErr error

	regListResp []domain.Registry
	regListErr  error

	regCreateReq  domain.CreateRegistryReq
	regCreateResp domain.Registry
	regCreateErr  error

	regUpdateReq  domain.UpdateRegistryReq
	regUpdateResp domain.Registry
	regUpdateErr  error

	regDeleteReq domain.DeleteRegistryReq
	regDeleteErr error
}

func (f *fakeVervServices) ListRegistries(_ context.Context) ([]domain.Registry, error) {
	return f.regListResp, f.regListErr
}

func (f *fakeVervServices) CreateRegistry(
	_ context.Context, req domain.CreateRegistryReq,
) (domain.Registry, error) {
	f.regCreateReq = req

	return f.regCreateResp, f.regCreateErr
}

func (f *fakeVervServices) UpdateRegistry(
	_ context.Context, req domain.UpdateRegistryReq,
) (domain.Registry, error) {
	f.regUpdateReq = req

	return f.regUpdateResp, f.regUpdateErr
}

func (f *fakeVervServices) DeleteRegistry(_ context.Context, req domain.DeleteRegistryReq) error {
	f.regDeleteReq = req

	return f.regDeleteErr
}

func (f *fakeVervServices) ListEnvironments(_ context.Context) ([]domain.Environment, error) {
	return f.listResp, f.listErr
}

func (f *fakeVervServices) CreateEnvironment(
	_ context.Context, _ domain.CreateEnvironmentReq,
) (domain.Environment, error) {
	return f.createResp, f.createErr
}

func (f *fakeVervServices) UpdateEnvironment(
	_ context.Context, _ domain.UpdateEnvironmentReq,
) (domain.Environment, error) {
	return f.updateResp, f.updateErr
}

func (f *fakeVervServices) DeleteEnvironment(_ context.Context, _ domain.DeleteEnvironmentReq) error {
	return f.deleteErr
}

func Test_ListEnvironments_ReturnsDefault(t *testing.T) {
	impl := &Impl{defaultSuffix: "node"}
	req := &pb.ListEnvironments_Request{}
	resp, err := impl.ListEnvironments(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, resp.GetEnvironments(), 1)
	require.Equal(t, int64(1), resp.GetEnvironments()[0].GetId())
	require.Equal(t, "PROD", resp.GetEnvironments()[0].GetName())
	require.Equal(t, "node", resp.GetEnvironments()[0].GetSuffix())
}

func Test_EnvironmentMutationsRejectSingleEnvironmentMode(t *testing.T) {
	impl := &Impl{}
	ctx := context.Background()
	createReq := &pb.CreateEnvironment_Request{Name: "staging"}
	_, err := impl.CreateEnvironment(ctx, createReq)
	require.ErrorIs(t, err, user_errors.ErrSingleEnvironmentMode)

	updateReq := &pb.UpdateEnvironment_Request{Id: 1}

	_, err = impl.UpdateEnvironment(ctx, updateReq)
	require.ErrorIs(t, err, user_errors.ErrSingleEnvironmentMode)

	deleteReq := &pb.DeleteEnvironment_Request{}

	_, err = impl.DeleteEnvironment(ctx, deleteReq)
	require.ErrorIs(t, err, user_errors.ErrSingleEnvironmentMode)
}
