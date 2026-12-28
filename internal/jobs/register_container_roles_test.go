package jobs

import (
	"context"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/tasks_queries"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	testRolesRoot    = "app"
	testRolesService = "ts"
	testRolesOther   = "metrics"
)

func Test_RegisterSidecarNames_ServiceIsRootKeepsPlan(t *testing.T) {
	t.Parallel()

	plan := networkGroupPlan{SidecarNames: []string{testRolesService, testRolesOther}}

	for _, serviceName := range []string{"", testRolesRoot} {
		for _, isStatefull := range []bool{false, true} {
			names, err := registerSidecarNames(plan, testRolesRoot, serviceName, isStatefull)
			require.NoError(t, err)
			require.Equal(t, plan.SidecarNames, names)
		}
	}
}

func Test_RegisterSidecarNames_ServiceOtherThanRoot(t *testing.T) {
	t.Parallel()

	plan := networkGroupPlan{SidecarNames: []string{testRolesOther, testRolesService}}

	cases := []struct {
		name        string
		isStatefull bool
		want        []string
	}{
		{"single node recreates every member including the service", false, []string{testRolesOther, testRolesService}},
		{"cluster binds the root and the rest but not the service", true, []string{testRolesRoot, testRolesOther}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			names, err := registerSidecarNames(plan, testRolesRoot, testRolesService, tc.isStatefull)
			require.NoError(t, err)
			require.Equal(t, tc.want, names)
		})
	}
}

func Test_RegisterSidecarNames_RejectsUnadoptableService(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		plan networkGroupPlan
	}{
		{"service already registered", networkGroupPlan{SidecarNames: []string{testRolesOther}}},
		{"root already registered", networkGroupPlan{IsRootRegistered: true, SidecarNames: []string{testRolesService}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := registerSidecarNames(tc.plan, testRolesRoot, testRolesService, false)
			require.ErrorIs(t, err, user_errors.ErrContainerAlreadyLinked)
		})
	}
}

func Test_RegisterSidecarGroup_RootIsServiceUsesContainerName(t *testing.T) {
	t.Parallel()

	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{ContainerName: testRolesRoot}}

	require.Equal(t, testRolesRoot, group.GetContainerName())
	require.Empty(t, group.GetServiceMemberName())
}

func Test_RegisterSidecarGroup_ServiceOtherThanRootNamesRootAndMember(t *testing.T) {
	t.Parallel()

	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{
		ContainerName:     testRolesService,
		RootContainerName: testRolesRoot,
	}}

	require.Equal(t, testRolesRoot, group.GetContainerName())
	require.Equal(t, testRolesService, group.GetServiceMemberName())
}

func Test_MemberLabelsFor_StampsServiceMemberWithoutSidecarMarker(t *testing.T) {
	t.Parallel()

	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{
		ServiceName:       testGroupService,
		ContainerName:     testRolesService,
		RootContainerName: testRolesRoot,
	}}

	member := memberLabelsFor(group, testRolesService)
	require.Equal(t, map[string]string{
		labels.VervServiceLabel: testGroupService,
		labels.DisplayNameLabel: testGroupService,
	}, member)

	plain := memberLabelsFor(group, testRolesOther)
	require.Equal(t, sidecarLabels(testGroupService), plain)
}

func Test_MemberLabelsFor_UsesPatternForServiceMember(t *testing.T) {
	t.Parallel()

	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{
		ServiceName:       testGroupService,
		ContainerName:     testRolesService,
		RootContainerName: testRolesRoot,
		Pattern:           velez_api.ServicePattern_SERVICE_PATTERN_COUCHDB,
	}}

	member := memberLabelsFor(group, testRolesService)
	require.Equal(t, registeredLabels(testGroupService, velez_api.ServicePattern_SERVICE_PATTERN_COUCHDB), member)
	require.Equal(t, sidecarLabels(testGroupService), memberLabelsFor(group, testRolesRoot))
}

func Test_ServiceMemberImage_OverridesOnlyServiceMember(t *testing.T) {
	t.Parallel()

	target := "couchdb"
	tag := "3.4"
	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{
		RootContainerName: testRolesRoot,
		ContainerName:     testRolesService,
		TargetImage:       &target,
		ImageTag:          &tag,
	}}

	image, err := serviceMemberImage(group, testRolesService, "couchdb:3.3")
	require.NoError(t, err)
	require.Equal(t, "couchdb:3.4", image)

	other, err := serviceMemberImage(group, testRolesOther, "couchdb:3.3")
	require.NoError(t, err)
	require.Equal(t, "couchdb:3.3", other)
}

func Test_MemberLabelsFor_RootIsServiceStampsEverySidecarPlain(t *testing.T) {
	t.Parallel()

	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{
		ServiceName:   testGroupService,
		ContainerName: testRolesRoot,
	}}

	require.Equal(t, sidecarLabels(testGroupService), memberLabelsFor(group, testRolesService))
}

func Test_IsRegisteredMemberOf_RecognisesWhatMemberLabelsForStamps(t *testing.T) {
	t.Parallel()

	group := registerSidecarGroup{payload: &velez_api.RegisterContainerTaskPayload{
		ServiceName:       testGroupService,
		ContainerName:     testRolesService,
		RootContainerName: testRolesRoot,
	}}

	serviceStamp := memberLabelsFor(group, testRolesService)
	sidecarStamp := memberLabelsFor(group, testRolesOther)

	require.True(t, isRegisteredMemberOf(group, testRolesService, serviceStamp))
	require.False(t, isRegisteredMemberOf(group, testRolesService, sidecarStamp))
	require.True(t, isRegisteredMemberOf(group, testRolesOther, sidecarStamp))
	require.False(t, isRegisteredMemberOf(group, testRolesOther, serviceStamp))
}

func Test_MemberCreateRequest_ServiceMemberKeepsStampedDisplayName(t *testing.T) {
	t.Parallel()

	source := newInspectedSidecar()

	req := memberCreateRequest("ts", serviceMemberLabels(testGroupService), "container:newroot", source)

	require.Equal(t, testGroupService, req.Config.Labels[labels.DisplayNameLabel])
	require.Equal(t, testGroupService, req.Config.Labels[labels.VervServiceLabel])
	require.NotContains(t, req.Config.Labels, labels.Sidecar)
	require.Equal(t, testKeepValue, req.Config.Labels[testKeepLabel])
}

func Test_PlanNetworkGroup_RecreatedServiceMemberIsRegistered(t *testing.T) {
	t.Parallel()

	stamped := serviceMemberLabels(testGroupService)
	sidecars := []container.Summary{newSidecarSummary(testRolesService, stamped)}

	plan := planNetworkGroup(map[string]string{}, "", sidecars, map[string]string{})

	require.Empty(t, plan.SidecarNames)
}

func Test_RecreatedRootNetworks(t *testing.T) {
	t.Parallel()

	for _, hasCustomNetworks := range []bool{false, true} {
		name := "primary_only"
		if hasCustomNetworks {
			name = "custom_primary_and_extra_networks"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			environment := test_helper.UniqueName(t, "roles")
			_, runtimes, cli := newRealUpgradeFixture(t, environment, environment)
			test_helper.EnsurePulled(t, cli, test_helper.HelloWorldAppImage)

			runtime, err := runtimes.Runtime(ctx, environment)
			require.NoError(t, err)

			primary := defaultBridgeNetwork
			extra := ""

			if hasCustomNetworks {
				primary = test_helper.UniqueName(t, "primary")
				extra = test_helper.UniqueName(t, "extra")

				for _, networkName := range []string{primary, extra} {
					opts := network.CreateOptions{Driver: "bridge"}
					created, createErr := cli.NetworkCreate(ctx, networkName, opts)
					require.NoError(t, createErr)
					t.Cleanup(func() { _ = cli.NetworkRemove(context.Background(), created.ID) })
				}
			}

			oldName := test_helper.UniqueName(t, "oldroot")
			oldConfig := &container.Config{Image: test_helper.HelloWorldAppImage}
			oldHost := &container.HostConfig{NetworkMode: container.NetworkMode(primary)}
			oldNetworking := &network.NetworkingConfig{}

			if hasCustomNetworks {
				oldNetworking.EndpointsConfig = map[string]*network.EndpointSettings{
					primary: {Aliases: []string{"primary-alias"}},
				}
			}

			oldRoot, err := cli.ContainerCreate(ctx, oldConfig, oldHost, oldNetworking, nil, oldName)
			require.NoError(t, err)
			t.Cleanup(func() { test_helper.RemoveContainer(t, cli, oldRoot.ID) })

			startOptions := container.StartOptions{}

			err = cli.ContainerStart(ctx, oldRoot.ID, startOptions)
			require.NoError(t, err)

			if hasCustomNetworks {
				endpoint := &network.EndpointSettings{Aliases: []string{"extra-alias"}}

				err = cli.NetworkConnect(ctx, extra, oldRoot.ID, endpoint)
				require.NoError(t, err)
			}

			info, err := cli.ContainerInspect(ctx, oldRoot.ID)
			require.NoError(t, err)

			config := &container.Config{Image: test_helper.HelloWorldAppImage}
			host := &container.HostConfig{}
			createReq := container_runtime.ContainerCreateRequest{
				Config:        &container_runtime.ContainerConfig{Config: config},
				HostConfig:    &container_runtime.HostConfig{HostConfig: host},
				ContainerName: oldName,
			}

			created, err := runtime.ContainerCreate(ctx, createReq)
			require.NoError(t, err)
			t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

			err = cli.ContainerStart(ctx, created.ID, startOptions)
			require.NoError(t, err)

			payload := &velez_api.RegisterContainerTaskPayload{
				Environment: environment, ServiceName: testRolesService,
				RootContainerId: info.ID, RootContainerName: oldName,
			}
			job := &recreateWithLabelsJob{
				jobsEngine: completedUpgradeEngine{}, runtimes: runtimes, req: payload, root: payload,
			}

			err = job.recreateRootAsSidecar(ctx)
			require.NoError(t, err)

			sidecar, err := cli.ContainerInspect(ctx, created.ID)
			require.NoError(t, err)

			if hasCustomNetworks {
				require.Contains(t, sidecar.NetworkSettings.Networks, primary)
				require.Contains(t, sidecar.NetworkSettings.Networks, extra)
				require.Contains(t, sidecar.NetworkSettings.Networks[primary].Aliases, "primary-alias")
				require.Contains(t, sidecar.NetworkSettings.Networks[extra].Aliases, "extra-alias")
				require.Contains(t, sidecar.NetworkSettings.Networks[primary].Aliases, oldName)
				require.Contains(t, sidecar.NetworkSettings.Networks[extra].Aliases, oldName)
			} else {
				require.Len(t, sidecar.NetworkSettings.Networks, 1)
				require.Contains(t, sidecar.NetworkSettings.Networks, defaultBridgeNetwork)
			}
		})
	}
}

type completedUpgradeEngine struct {
	Engine
}

func (completedUpgradeEngine) Enqueue(
	context.Context, string, string, any,
) (tasks_queries.VelezTask, error) {
	return tasks_queries.VelezTask{}, nil
}

func (completedUpgradeEngine) Watch(context.Context, string, string) <-chan tasks_queries.VelezTask {
	tasks := make(chan tasks_queries.VelezTask, 1)
	tasks <- tasks_queries.VelezTask{Status: tasks_queries.VelezTaskStatusDONE}

	close(tasks)

	return tasks
}

func Test_RecreatedRootNetworks_NonEndpointModes(t *testing.T) {
	t.Parallel()

	for _, mode := range []container.NetworkMode{hostNetwork, noneNetwork, "container:other"} {
		oldRoot := newSwitchOldRoot()

		oldRoot.HostConfig.NetworkMode = mode

		err := attachMovedNetworks(t.Context(), nil, "new", oldRoot, defaultNetworkMode)
		require.NoError(t, err)
	}
}
