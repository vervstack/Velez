//go:build e2e_full

package e2e

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	goproto "google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/patterns"
)

const (
	haproxyPublishingOff      = "off"
	haproxyPublishingAuto     = "auto"
	haproxyPublishingExplicit = "explicit"
)

type HaproxyBalancerSuite struct {
	suite.Suite

	plane Plane
}

func (s *HaproxyBalancerSuite) Test_RepointsPostgresTraffic() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	suffix := "-" + string(s.plane.Mode)
	pgA := createPgWithCleanup(t, env, "e2e-haproxy-a"+suffix)
	pgB := createPgWithCleanup(t, env, "e2e-haproxy-b"+suffix)

	seedHaproxyMarker(t, env, pgA, "A")
	seedHaproxyMarker(t, env, pgB, "B")

	name := "e2e-haproxy" + suffix
	port := haproxyFixturePort(t, env, pgA, pgB)

	createHaproxyAndAwait(t, env, name, pgA.GetName(), port)

	balancer := findHaproxyInstance(t, env, name)
	require.Equal(t, pgA.GetName(), balancer.GetMasterPgInstance())
	require.Equal(t, port, balancer.GetPort())

	requireHaproxyMarker(t, env, balancer.GetPort(), pgA.GetName(), "A")
	selectHaproxyMasterAndAwait(t, env, name, pgB.GetName())
	requireHaproxyMarker(t, env, balancer.GetPort(), pgB.GetName(), "B")

	updated := findHaproxyInstance(t, env, name)
	require.Equal(t, pgB.GetName(), updated.GetMasterPgInstance())

	dropHaproxyAndAwait(t, env, name)
	dropPgAndAwait(t, env, pgB.GetName())
	dropPgAndAwait(t, env, pgA.GetName())
}

func (s *HaproxyBalancerSuite) Test_MediumBoxResources() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	name := "e2e-haproxy-medium-" + string(s.plane.Mode)
	req := &velez_api.CreateHaproxyInstance_Request{
		Name: name, Box: goproto.String("medium"), PublishPort: goproto.Bool(false),
	}

	createHaproxyRequestAndAwait(t, env, req)

	inspected, err := env.DockerClient().ContainerInspect(t.Context(), domain.HaproxyServiceName(name))
	require.NoError(t, err)
	require.NotNil(t, inspected.HostConfig)
	require.Equal(t, int64(1_000_000_000), inspected.HostConfig.NanoCPUs)
	require.Equal(t, int64(1<<30), inspected.HostConfig.Memory)

	dropHaproxyAndAwait(t, env, name)
}

//nolint:tparallel // Port modes share one environment and allocate from its pool sequentially.
func (s *HaproxyBalancerSuite) Test_PublishingModes() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	suffix := "-" + string(s.plane.Mode)
	pg := createPgWithCleanup(t, env, "e2e-haproxy-ports"+suffix)
	seedHaproxyMarker(t, env, pg, "P")

	for _, mode := range []string{haproxyPublishingOff, haproxyPublishingExplicit, haproxyPublishingAuto} {
		t.Run(mode, func(t *testing.T) {
			name := "e2e-haproxy-" + mode + suffix
			req := &velez_api.CreateHaproxyInstance_Request{
				Name: name, MasterPgInstance: pg.GetName(), PublishPort: goproto.Bool(mode != haproxyPublishingOff),
			}

			if mode == haproxyPublishingExplicit {
				req.Port = goproto.Uint32(haproxyFixturePort(t, env, pg, pg))
			}

			instance := createHaproxyRequestAndAwait(t, env, req)
			inspected, err := env.DockerClient().ContainerInspect(t.Context(), domain.HaproxyServiceName(name))
			require.NoError(t, err)
			require.NotNil(t, inspected.HostConfig)

			if mode == haproxyPublishingOff {
				require.Empty(t, inspected.HostConfig.PortBindings)
				require.EqualValues(t, domain.HaproxyDefaultPort, instance.GetPort())
			} else {
				requireHaproxyPortBinding(t, inspected.HostConfig.PortBindings, instance.GetPort())
				requireHaproxyMarker(t, env, instance.GetPort(), pg.GetName(), "P")

				if mode == haproxyPublishingAuto {
					require.NotEqualValues(t, domain.HaproxyDefaultPort, instance.GetPort())
				}
			}

			dropHaproxyAndAwait(t, env, name)
		})
	}

	dropPgAndAwait(t, env, pg.GetName())
}

func (s *HaproxyBalancerSuite) Test_PublishingErrorsAndRetry() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	suffix := "-" + string(s.plane.Mode)
	pg := createPgWithCleanup(t, env, "e2e-haproxy-errors"+suffix)
	seedHaproxyMarker(t, env, pg, "R")

	name := "e2e-haproxy-retry" + suffix
	occupied := pg.GetExposedPort()
	req := &velez_api.CreateHaproxyInstance_Request{
		Name: name, MasterPgInstance: pg.GetName(), PublishPort: goproto.Bool(true), Port: &occupied,
	}

	task := createHaproxyTask(t, env, req)
	require.Equal(t, velez_api.TaskStatus_FAILED, task.GetStatus())
	require.Contains(t, task.GetError(), fmt.Sprintf("Port %d is already in use", occupied))

	freePort := haproxyFixturePort(t, env, pg, pg)

	req.Port = &freePort

	instance := createHaproxyRequestAndAwait(t, env, req)
	requireHaproxyMarker(t, env, instance.GetPort(), pg.GetName(), "R")
	dropHaproxyAndAwait(t, env, name)

	reused := createHaproxyRequestAndAwait(t, env, req)
	require.Equal(t, freePort, reused.GetPort())
	requireHaproxyMarker(t, env, reused.GetPort(), pg.GetName(), "R")
	dropHaproxyAndAwait(t, env, name)

	outsideName := "e2e-haproxy-outside" + suffix
	outsidePort := uint32(1)
	outsideReq := &velez_api.CreateHaproxyInstance_Request{
		Name: outsideName, MasterPgInstance: pg.GetName(), PublishPort: goproto.Bool(true), Port: &outsidePort,
	}
	outsideTask := createHaproxyTask(t, env, outsideReq)
	require.Equal(t, velez_api.TaskStatus_FAILED, outsideTask.GetStatus())
	require.Contains(t, outsideTask.GetError(), "outside the configured port pool")

	dropPgAndAwait(t, env, pg.GetName())
}

func (s *HaproxyBalancerSuite) Test_LegacyPublishingDefaults() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	suffix := "-" + string(s.plane.Mode)
	pg := createPgWithCleanup(t, env, "e2e-haproxy-old-pg"+suffix)
	seedHaproxyMarker(t, env, pg, "L")

	name := "e2e-haproxy-legacy" + suffix
	req := &velez_api.CreateHaproxyInstance_Request{Name: name, MasterPgInstance: pg.GetName()}

	instance := createHaproxyRequestAndAwait(t, env, req)
	require.EqualValues(t, domain.HaproxyDefaultPort, instance.GetPort())

	inspected, err := env.DockerClient().ContainerInspect(t.Context(), domain.HaproxyServiceName(name))
	require.NoError(t, err)
	require.NotNil(t, inspected.HostConfig)
	requireHaproxyPortBinding(t, inspected.HostConfig.PortBindings, domain.HaproxyDefaultPort)
	requireHaproxyMarker(t, env, instance.GetPort(), pg.GetName(), "L")

	dropHaproxyAndAwait(t, env, name)
	dropPgAndAwait(t, env, pg.GetName())
}

func (s *HaproxyBalancerSuite) Test_VcnAutomaticPublishing() {
	t := s.T()

	hs := getSharedHeadscale(t)
	env := s.plane.NewEnvironment(t, WithState(t, WithStateVcnEnabled(hs.apiURL, hs.apiKey, hs.loginURL)))
	suffix := "-" + string(s.plane.Mode)
	pg := createPgWithCleanup(t, env, "e2e-haproxy-vcn-pg"+suffix)
	seedHaproxyMarker(t, env, pg, "V")

	name := "e2e-haproxy-vcn" + suffix
	namespaceReq := &velez_api.CreateVcnNamespace_Request{Name: name}
	namespace, err := env.VpnClient().CreateNamespace(t.Context(), namespaceReq)
	require.NoError(t, err)
	t.Cleanup(func() {
		deleteReq := &velez_api.DeleteVcnNamespace_Request{Id: namespace.GetNamespace().GetId()}

		_, _ = env.VpnClient().DeleteNamespace(context.Background(), deleteReq)
	})

	authKey := hs.issueSingleUseKey(t, namespace.GetNamespace().GetId())
	bootstrapReq := &velez_api.BootstrapVcnSidecar_Request{
		Name: name, AuthKey: authKey, LoginServerUrl: hs.loginURL,
		Ports: []*velez_api.Port{{Protocol: velez_api.Port_tcp}},
	}
	bootstrap, err := env.HaproxyClient().BootstrapVcnSidecar(t.Context(), bootstrapReq)
	require.NoError(t, err)
	require.NotEmpty(t, bootstrap.GetContainerId())
	require.NotZero(t, bootstrap.GetPublishedPort())
	require.NotEqualValues(t, domain.HaproxyDefaultPort, bootstrap.GetPublishedPort())

	req := &velez_api.CreateHaproxyInstance_Request{
		Name: name, MasterPgInstance: pg.GetName(), PublishPort: goproto.Bool(true),
		SidecarContainerId: &bootstrap.ContainerId,
	}
	instance := createHaproxyRequestAndAwait(t, env, req)
	require.Equal(t, bootstrap.GetPublishedPort(), instance.GetPort())

	sidecar, err := env.DockerClient().ContainerInspect(t.Context(), bootstrap.GetContainerId())
	require.NoError(t, err)
	require.NotNil(t, sidecar.HostConfig)
	requireHaproxyPortBinding(t, sidecar.HostConfig.PortBindings, bootstrap.GetPublishedPort())
	requireHaproxyMarker(t, env, bootstrap.GetPublishedPort(), pg.GetName(), "V")

	dropHaproxyAndAwait(t, env, name)
	dropPgAndAwait(t, env, pg.GetName())
}

//nolint:tparallel // The suite method calls t.Parallel inside RunPlaneSuite.
func Test_HaproxyBalancer(t *testing.T) {
	t.Parallel()

	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &HaproxyBalancerSuite{plane: plane}
	})
}

func haproxyFixturePort(t *testing.T, env *TestEnvironment, pgA, pgB *velez_api.PgInstance) uint32 {
	t.Helper()

	// Velez's own allocator hands out slot ports from the front of
	// AvailablePorts, so the balancer takes the last free one (the same
	// convention as reserveVelezHostPort).
	available := env.Cfg.Environment.AvailablePorts

	for _, availablePort := range slices.Backward(available) {
		port := uint32(availablePort)

		if port != pgA.GetExposedPort() && port != pgB.GetExposedPort() {
			return port
		}
	}

	t.Fatal("no free port in the Velez fixture's port range")

	return 0
}

func createHaproxyAndAwait(t *testing.T, env *TestEnvironment, name, master string, port uint32) {
	t.Helper()

	req := &velez_api.CreateHaproxyInstance_Request{Name: name, MasterPgInstance: master, Port: &port}
	createHaproxyRequestAndAwait(t, env, req)
}

func createHaproxyRequestAndAwait(
	t *testing.T, env *TestEnvironment, req *velez_api.CreateHaproxyInstance_Request,
) *velez_api.HaproxyInstance {
	t.Helper()

	task := createHaproxyTask(t, env, req)
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())

	return findHaproxyInstance(t, env, req.GetName())
}

func createHaproxyTask(
	t *testing.T, env *TestEnvironment, req *velez_api.CreateHaproxyInstance_Request,
) *velez_api.TaskStatus {
	t.Helper()

	dockerClient := env.DockerClient()
	name := req.GetName()
	serviceName := domain.HaproxyServiceName(name)
	sidecarName := serviceName + "-" + patterns.TailscaleSidecarSuffix
	volumeName := domain.HaproxyConfigVolumeName(name)
	removeOpts := container.RemoveOptions{Force: true}
	remove := func(includeSidecar bool) {
		ctx := context.Background()

		_ = dockerClient.ContainerRemove(ctx, serviceName, removeOpts)
		if includeSidecar {
			_ = dockerClient.ContainerRemove(ctx, sidecarName, removeOpts)
		}

		_ = dockerClient.VolumeRemove(ctx, volumeName, true)
	}

	remove(false)
	t.Cleanup(func() { remove(true) })

	resp, err := env.HaproxyClient().CreateHaproxyInstance(t.Context(), req)
	require.NoError(t, err)

	return env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
}

func requireHaproxyPortBinding(t *testing.T, bindings nat.PortMap, port uint32) {
	t.Helper()

	key := nat.Port(strconv.FormatUint(uint64(port), 10) + "/tcp")
	require.Len(t, bindings[key], 1)
	require.Equal(t, strconv.FormatUint(uint64(port), 10), bindings[key][0].HostPort)
}

func findHaproxyInstance(t *testing.T, env *TestEnvironment, name string) *velez_api.HaproxyInstance {
	t.Helper()

	req := &velez_api.ListHaproxyInstances_Request{}

	resp, err := env.HaproxyClient().ListHaproxyInstances(t.Context(), req)
	require.NoError(t, err)

	for _, instance := range resp.GetInstances() {
		if instance.GetName() == name {
			return instance
		}
	}

	t.Fatalf("expected HAProxy instance %q in ListHaproxyInstances", name)

	return nil
}

func seedHaproxyMarker(t *testing.T, env *TestEnvironment, pg *velez_api.PgInstance, marker string) {
	t.Helper()

	query := fmt.Sprintf("CREATE TABLE balancer_marker(v text); INSERT INTO balancer_marker VALUES ('%s')", marker)
	runReplicationSql(t, env, pg, pg.GetDbName(), query)
}

func requireHaproxyMarker(t *testing.T, env *TestEnvironment, port uint32, pgName, marker string) {
	t.Helper()

	creds := getPgCredentials(t, env, pgName)
	dsn, err := url.Parse(creds.GetDsn())
	require.NoError(t, err)

	dsn.Host = dindGatewayAddr(t, int(port))

	db := openPostgresViaDind(t, dsn.String(), env.DindDialContext)

	awaitPgReady(t, db)
	requirePgFixtureValue(t, db, "SELECT v FROM balancer_marker", marker)

	err = db.Close()
	require.NoError(t, err)
}

func selectHaproxyMasterAndAwait(t *testing.T, env *TestEnvironment, name, master string) {
	t.Helper()

	req := &velez_api.SelectHaproxyMaster_Request{Name: name, MasterPgInstance: master}

	resp, err := env.HaproxyClient().SelectHaproxyMaster(t.Context(), req)
	require.NoError(t, err)

	task := env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())
}

func dropHaproxyAndAwait(t *testing.T, env *TestEnvironment, name string) {
	t.Helper()

	req := &velez_api.DropHaproxyInstance_Request{Name: name}

	resp, err := env.HaproxyClient().DropHaproxyInstance(t.Context(), req)
	require.NoError(t, err)

	task := env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())
}
