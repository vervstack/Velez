package jobs

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/service_manager/pgaas/pgdeploy"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage/resource_boxes"
)

const (
	publishingTestPort      = 53741
	publishingExistingAlias = "existing"
)

func publishingPortsForTest(t *testing.T, count int) []int {
	t.Helper()

	listeners := make([]net.Listener, 0, count)
	pool := make([]int, 0, count)

	for range count {
		listenConfig := net.ListenConfig{}

		listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)

		address, isTcp := listener.Addr().(*net.TCPAddr)
		require.True(t, isTcp)

		listeners = append(listeners, listener)
		pool = append(pool, address.Port)
	}

	for _, listener := range listeners {
		require.NoError(t, listener.Close())
	}

	return pool
}

func Test_PublishingModes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		published *bool
		requested *uint32
	}{
		{name: "unpublished", published: goproto.Bool(false)},
		{name: "auto", published: goproto.Bool(true)},
		{name: "explicit", published: goproto.Bool(true), requested: goproto.Uint32(publishingTestPort)},
		{name: "legacy", published: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			poolPorts := publishingPortsForTest(t, 1)
			if tc.requested != nil {
				*tc.requested = uint32(poolPorts[0]) //nolint:gosec
			}

			boxes := resource_boxes.NewStatic()
			creds := pgdeploy.Credentials{}
			pgReq := domain.CreatePgInstanceReq{Name: tc.name, IsPortPublished: tc.published}

			if tc.requested != nil {
				pgReq.ExposeToPort = *tc.requested
			}

			_, pg, err := pgdeploy.BuildDeployRequest(t.Context(), boxes, pgReq, creds)
			require.NoError(t, err)

			registryReq := &velez_api.CreateRegistryInstance_Request{
				Name: tc.name, IsPortPublished: tc.published, ExposeToPort: tc.requested,
			}
			registryPayload := &velez_api.CreateRegistryInstanceTaskPayload{Request: registryReq}
			pool := ports.NewPortManager(poolPorts, nil)
			registry := &resolveRegistryPortsJob{
				ports: deployPortHolds{manager: pool}, payload: registryPayload,
			}

			err = registry.Do(t.Context())
			require.NoError(t, err)

			_, registryDeploy, err := buildRegistryDeployRequest(
				t.Context(), boxes, registryReq, registryPayload.GetExposedPort(), "registry-"+tc.name,
			)
			require.NoError(t, err)

			if tc.published != nil && !*tc.published {
				require.Empty(t, pg.GetSettings().GetPorts())
				require.Empty(t, registryDeploy.GetSettings().GetPorts())
				require.Zero(t, registryPayload.GetExposedPort())
				require.Equal(t, []string{pg.GetName()}, vervonomicon.EnvironmentNetworkBind(pg).GetAliases())

				registryAliases := vervonomicon.EnvironmentNetworkBind(registryDeploy).GetAliases()
				require.Equal(t, []string{registryDeploy.GetName()}, registryAliases)

				return
			}

			require.Len(t, pg.GetSettings().GetPorts(), 1)
			require.Equal(t, tc.requested, pg.GetSettings().GetPorts()[0].ExposedTo)
			require.Len(t, registryDeploy.GetSettings().GetPorts(), 1)
			require.EqualValues(t, poolPorts[0], registryDeploy.GetSettings().GetPorts()[0].GetExposedTo())
		})
	}
}

func Test_S3PublishingKeepsAuxiliaryPortsIndependent(t *testing.T) {
	t.Parallel()

	for _, isPublished := range []bool{false, true} {
		for _, isWebUiEnabled := range []bool{false, true} {
			pool := ports.NewPortManager(publishingPortsForTest(t, 3), nil)
			req := &velez_api.CreateS3Instance_Request{
				Name: "test", IsPortPublished: goproto.Bool(isPublished), EnableWebUi: isWebUiEnabled,
			}
			payload := &velez_api.CreateS3InstanceTaskPayload{Request: req}
			job := &resolveS3PortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

			err := job.Do(t.Context())
			require.NoError(t, err)
			require.Equal(t, isPublished, payload.GetExposedPort() != 0)
			require.Equal(t, isWebUiEnabled, payload.GetWebUiExposedPort() != 0)
			require.NotZero(t, payload.GetAdminExposedPort())

			hostPorts := map[int]uint32{
				domain.S3ApiContainerPort:   payload.GetExposedPort(),
				domain.S3AdminContainerPort: payload.GetAdminExposedPort(),
			}

			var extraPorts []int

			if isWebUiEnabled {
				hostPorts[domain.S3WebUiContainerPort] = payload.GetWebUiExposedPort()
				extraPorts = append(extraPorts, domain.S3WebUiContainerPort)
			}

			_, deployment, err := resolveS3Descriptor(
				t.Context(), resource_boxes.NewStatic(), s3GarageDescriptorName, "", "", hostPorts, nil, extraPorts,
			)
			require.NoError(t, err)

			mappings := make(map[int]uint32)
			for _, port := range deployment.GetSettings().GetPorts() {
				mappings[int(port.GetServicePortNumber())] = port.GetExposedTo()
			}

			if !isPublished {
				delete(hostPorts, domain.S3ApiContainerPort)
			}

			require.Equal(t, hostPorts, mappings)
		}
	}
}

func Test_S3LegacyPublishingDefaultsToAutomatic(t *testing.T) {
	t.Parallel()

	pool := ports.NewPortManager(publishingPortsForTest(t, 2), nil)
	payload := &velez_api.CreateS3InstanceTaskPayload{
		Request: &velez_api.CreateS3Instance_Request{Name: "legacy"},
	}
	job := &resolveS3PortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

	err := job.Do(t.Context())
	require.NoError(t, err)
	require.NotZero(t, payload.GetExposedPort())
	require.NotZero(t, payload.GetAdminExposedPort())
}

func Test_S3ExplicitPortIsReservedBeforeAutomaticPorts(t *testing.T) {
	t.Parallel()

	pool := ports.NewPortManager([]int{publishingTestPort}, nil)
	req := &velez_api.CreateS3Instance_Request{
		IsPortPublished: goproto.Bool(true), ExposeToPort: goproto.Uint32(publishingTestPort),
	}
	payload := &velez_api.CreateS3InstanceTaskPayload{Request: req}
	job := &resolveS3PortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

	err := job.Do(t.Context())
	require.ErrorContains(t, err, "No ports are available for automatic selection")
	require.EqualValues(t, publishingTestPort, payload.GetExposedPort())

	err = job.Rollback(t.Context())
	require.NoError(t, err)

	err = pool.LockPort(publishingTestPort)
	require.NoError(t, err)
}

func Test_EnvironmentNetworkBindUnpublished(t *testing.T) {
	t.Parallel()

	req := &velez_api.CreateSmerd_Request{
		Name: "logical-service",
		Settings: &velez_api.Container_Settings{
			Network: []*velez_api.NetworkBind{
				{NetworkName: env.VervNetwork, Aliases: []string{publishingExistingAlias}},
				{NetworkName: env.VervNetwork, Aliases: []string{publishingExistingAlias, "another"}},
			},
		},
	}
	want := []string{publishingExistingAlias, "another", "logical-service"}

	require.Equal(t, want, vervonomicon.EnvironmentNetworkBind(req).GetAliases())
	require.Equal(t, []string{publishingExistingAlias}, req.GetSettings().GetNetwork()[0].GetAliases())
}

func Test_PortSelectionError(t *testing.T) {
	t.Parallel()

	pool := ports.NewPortManager([]int{publishingTestPort}, []uint32{publishingTestPort})
	explicit := deployPortHolds{manager: pool}
	reservation := newPortReservation("prod", "registry", "deployment")

	_, err := explicit.hold(t.Context(), reservation, publishingTestPort)
	require.ErrorContains(t, err, "Port 53741 is already in use")

	_, err = explicit.hold(t.Context(), reservation, publishingTestPort+1)
	require.ErrorContains(t, err, "Port 53742 is outside the configured port pool")

	_, err = explicit.hold(t.Context(), reservation, 0)
	require.ErrorContains(t, err, "No ports are available for automatic selection")
}

type dockerPublishingError string

func (e dockerPublishingError) Error() string {
	return string(e)
}

func Test_DockerPublishError(t *testing.T) {
	t.Parallel()

	for _, message := range []string{
		"Bind for 0.0.0.0:53741 failed: port is already allocated",
		"failed to bind host port 0.0.0.0:53741/tcp: address already in use",
		"failed to bind host port for 0.0.0.0:53741:172.19.0.2:80/tcp: address already in use",
		"Bind for :::53741 failed: port is already allocated",
		"failed to start userland proxy: listen tcp6 [::]:53741: bind: address already in use",
	} {
		err := dockerPublishingError(message)
		require.ErrorContains(t, dockerPublishError(err), "Port 53741 is already in use")
	}

	err := dockerPublishingError("container name is already in use by container abc")
	require.ErrorIs(t, dockerPublishError(err), err)
}

func Test_S3ExplicitPortLeavesDistinctAutomaticPorts(t *testing.T) {
	t.Parallel()

	poolPorts := publishingPortsForTest(t, 3)
	pool := ports.NewPortManager(poolPorts, nil)
	exposedPort := uint32(poolPorts[0]) //nolint:gosec
	req := &velez_api.CreateS3Instance_Request{
		IsPortPublished: goproto.Bool(true), ExposeToPort: goproto.Uint32(exposedPort), EnableWebUi: true,
	}
	payload := &velez_api.CreateS3InstanceTaskPayload{Request: req}
	job := &resolveS3PortsJob{ports: deployPortHolds{manager: pool}, payload: payload}

	err := job.Do(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, poolPorts[0], payload.GetExposedPort())

	want := []uint32{uint32(poolPorts[1]), uint32(poolPorts[2])} //nolint:gosec
	got := []uint32{payload.GetAdminExposedPort(), payload.GetWebUiExposedPort()}
	require.ElementsMatch(t, want, got)
}
