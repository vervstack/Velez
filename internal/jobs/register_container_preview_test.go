package jobs

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"
	protobuf "google.golang.org/protobuf/proto"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func TestOnboardPreviewBindingWithRealDocker(t *testing.T) {
	t.Parallel()

	_, runtimes, cli := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)
	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	name := test_helper.UniqueName(t, "preview_binding")
	test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

	config := &container_runtime.ContainerConfig{Config: &container.Config{
		Image: test_helper.HelloWorldAppImage, Env: []string{"SECRET_TOKEN=secret", "A=one"},
	}}
	create := container_runtime.ContainerCreateRequest{Config: config, ContainerName: name}
	created, err := runtime.ContainerCreate(t.Context(), create)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, name) })

	err = runtime.Start(t.Context(), created.ID)
	require.NoError(t, err)

	info, found, err := runtime.InspectAny(t.Context(), created.ID)
	require.NoError(t, err)
	require.True(t, found)

	store := newSyncNetworksTestStorage(t)
	secretStore := secrets.New(store)
	req := &pb.RegisterContainer_Request{
		ContainerId: created.ID, ServiceName: name, Environment: environments.DefaultEnvironmentName,
	}
	request, err := vervonomicon.OnboardRequestBytes(req)
	require.NoError(t, err)

	opts := vervonomicon.OnboardOptions{ServiceName: name, Environment: environments.DefaultEnvironmentName}
	target, err := vervonomicon.OnboardFiles(nil, info, info, opts)
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(target, opts.Environment)
	require.NoError(t, err)

	blocks := vervonomicon.OnboardDiffBlocks(info, info, opts, descriptor)
	snapshot := vervonomicon.OnboardSnapshot{Target: target, Request: request, Blocks: blocks}
	token, err := vervonomicon.SealOnboardSnapshot(snapshot)
	require.NoError(t, err)
	require.NotContains(t, token, "secret")

	decoded, err := vervonomicon.OpenOnboardSnapshot(token)
	require.NoError(t, err)
	require.Equal(t, snapshot.Target, decoded.Target)

	_, err = vervonomicon.OpenOnboardSnapshot(token + "invalid")
	require.Error(t, err)

	raw, err := json.Marshal(snapshot)
	require.NoError(t, err)

	owner := name + "/task"

	err = secretStore.Put(t.Context(), RegisteredOnboardPreviewSecretRef(owner), string(raw))
	require.NoError(t, err)

	payload := &pb.RegisterContainerTaskPayload{ContainerId: created.ID, ServiceName: name,
		Environment: environments.DefaultEnvironmentName, OnboardPreviewSecretOwner: owner}
	check := checkOnboardPreviewJob{payload: payload, runtimes: runtimes, storage: store, secrets: secretStore}
	taskParams := tasks_queries.CreateTaskParams{EntityID: owner, Action: "test-onboard-rollback"}
	task, err := store.Tasks().CreateTask(t.Context(), taskParams)
	require.NoError(t, err)

	var calls []string

	failing := &orderedJob{name: "failure", log: &calls, failure: user_errors.ErrOnboardPreviewStale}
	storeJob := &registerVervonomiconJob{payload: payload, storage: store, secrets: secretStore}
	named := []NamedJob{{Name: "check", Job: &check}, {Name: "store", Job: storeJob}, {Name: "failure", Job: failing}}
	worker := NewTaskWorker(store.Tasks(), store.Jobs(), NewRegistry(), "onboard-rollback", time.Second, 1)

	err = worker.runJobs(t.Context(), task.ID, payload, named)
	require.ErrorIs(t, err, user_errors.ErrOnboardPreviewStale)

	current, err := store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)
	require.Nil(t, current)

	_, err = secretStore.Get(t.Context(), RegisteredOnboardPreviewSecretRef(owner))
	require.ErrorIs(t, err, user_errors.ErrSecretNotFound)

	err = secretStore.Put(t.Context(), RegisteredOnboardPreviewSecretRef(owner), string(raw))
	require.NoError(t, err)

	err = check.Do(t.Context())
	require.NoError(t, err)

	commit := registerVervonomiconJob{payload: payload, storage: store, secrets: secretStore}

	err = commit.Do(t.Context())
	require.NoError(t, err)

	actual, err := store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, target, actual)

	err = commit.Do(t.Context())
	require.NoError(t, err)

	conflicting := map[string][]byte{"another.yaml": []byte("changed")}

	err = store.Vervonomicons().Put(t.Context(), name, conflicting)
	require.NoError(t, err)

	err = check.Do(t.Context())
	require.ErrorIs(t, err, user_errors.ErrOnboardPreviewStale)

	err = commit.Do(t.Context())
	require.ErrorIs(t, err, user_errors.ErrOnboardPreviewStale)

	actual, err = store.Vervonomicons().Get(t.Context(), name)
	require.NoError(t, err)
	require.Equal(t, conflicting, actual)

	err = check.Rollback(t.Context())
	require.NoError(t, err)
}

func TestRegisterOnboardOptionsRoundTrip(t *testing.T) {
	t.Parallel()

	input := &pb.RegisterContainerTaskPayload{
		IsOnboardOptionsRecorded: true, IsOnboardCluster: true, KeepPortMapping: false, Environment: "checkpoint-env",
		IsOnboardKeepingPorts: true,
		Ports:                 []*pb.Port{{ServicePortNumber: 80, ExposedTo: protobuf.Uint32(8080)}},
		BindMountLinks: []*pb.RegisterContainer_Request_BindMountLink{{
			Source: "/checkpoint", VolumeName: protobuf.String("data"),
		}},
	}
	raw, err := json.Marshal(input)
	require.NoError(t, err)

	var output pb.RegisterContainerTaskPayload

	err = json.Unmarshal(raw, &output)
	require.NoError(t, err)
	require.True(t, output.GetIsOnboardOptionsRecorded())
	require.True(t, output.GetIsOnboardCluster())
	require.True(t, output.GetIsOnboardKeepingPorts())
	require.False(t, output.GetKeepPortMapping())
	require.Equal(t, uint32(8080), output.GetPorts()[0].GetExposedTo())
	require.Equal(t, "data", output.GetBindMountLinks()[0].GetVolumeName())

	legacy := &checkOnboardPreviewJob{payload: &pb.RegisterContainerTaskPayload{}}

	err = legacy.Do(t.Context())
	require.ErrorIs(t, err, user_errors.ErrOnboardOptionsMissing)
}
