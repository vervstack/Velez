package container_manager

import (
	"context"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/tests/test_helper"
)

type lifecycleEnvironments struct {
	storage storage.EnvironmentsStorage
}

func (p lifecycleEnvironments) Environments() storage.EnvironmentsStorage {
	return p.storage
}

func TestContainerLifecycle(t *testing.T) {
	t.Parallel()

	cli := newDockerClientOrSkip(t)
	ctx := t.Context()

	const imageName = "alpine:3.20"

	test_helper.EnsurePulled(t, cli, imageName)

	provider := lifecycleEnvironments{storage: environments.NewStatic([]string{testStageEnvironment}, "")}
	resolver := container_runtime.NewResolver(cli, "", nil, provider)
	runtime, err := resolver.Runtime(ctx, testStageEnvironment)
	require.NoError(t, err)

	config := &container_runtime.ContainerConfig{Config: &container.Config{
		Image: imageName, Cmd: []string{"sleep", "300"},
	}}
	req := container_runtime.ContainerCreateRequest{Config: config, ContainerName: "lifecycle-" + uuid.NewString()}
	created, err := runtime.ContainerCreate(ctx, req)
	require.NoError(t, err)
	t.Cleanup(func() {
		opts := container.RemoveOptions{Force: true}

		_ = cli.ContainerRemove(context.WithoutCancel(ctx), created.ID, opts)
	})

	svc := &ContainerServiceImpl{runtimes: resolver}

	preview := &velez_api.PreviewRegisterContainer_Request{
		ContainerId: created.ID, Environment: testStageEnvironment, ServiceName: "service",
		RegisterRequest: &velez_api.RegisterContainer_Request{
			ContainerId: created.ID, Environment: testStageEnvironment, ServiceName: "different",
		},
	}

	_, err = svc.PreviewRegisterContainer(ctx, preview)
	require.ErrorIs(t, err, user_errors.ErrPreviewRequestMismatch)

	missingID := uuid.NewString()

	err = svc.StartContainer(ctx, missingID, "PROD")
	require.ErrorIs(t, err, user_errors.ErrNoSuchContainer)

	err = svc.StopContainer(ctx, missingID, "PROD")
	require.ErrorIs(t, err, user_errors.ErrNoSuchContainer)

	err = svc.RestartContainer(ctx, missingID, "PROD")
	require.ErrorIs(t, err, user_errors.ErrNoSuchContainer)

	err = svc.StartContainer(ctx, created.ID, testStageEnvironment)
	require.NoError(t, err)

	info, err := cli.ContainerInspect(ctx, created.ID)
	require.NoError(t, err)
	require.True(t, info.State.Running)

	err = svc.RestartContainer(ctx, created.ID, testStageEnvironment)
	require.NoError(t, err)

	err = svc.StopContainer(ctx, created.ID, testStageEnvironment)
	require.NoError(t, err)

	info, err = cli.ContainerInspect(ctx, created.ID)
	require.NoError(t, err)
	require.False(t, info.State.Running)
}
