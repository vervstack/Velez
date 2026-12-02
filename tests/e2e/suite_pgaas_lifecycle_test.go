//go:build e2e_full

package e2e

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
)

const (
	// pgaasLifecycleInstanceName is a fixed, suite-unique name. Unlike
	// jobs.RegistryServiceName (a node runs only one registry), pgaas has no
	// such singleton constraint - an instance name is caller-chosen and this
	// one doesn't collide with any other suite's fixed names, so this suite
	// is safe to run t.Parallel() against its siblings; it force-removes its
	// own container/volume before and after regardless.
	pgaasLifecycleInstanceName = "e2e-pgaas-lifecycle"

	// pgaasLifecycleServiceName is the name pgaas gives the service, container,
	// volume prefix and create_smerd task entity: the caller's name behind
	// labels.PgaasNamePrefix.
	pgaasLifecycleServiceName = labels.PgaasNamePrefix + pgaasLifecycleInstanceName

	pgaasLifecycleRequestHost    = "velez.example.test:53890"
	publishingFixtureEntryPoint  = "sleep"
	pgaasPublishingContainerPort = "5432/tcp"
	pgaasPublishingClusterSuffix = "pgpub"
)

// PgaasLifecycleSuite exercises Postgres-as-a-Service end to end in plain
// single-node/local_storage mode (no WithMatreshka) - the mode the "instance
// is always called velez no matter the name I input" bug report was about.
// Before the fix, single-node ListPgInstances joined every pg_instances row
// onto service id 0 and resolved it to the synthetic "velez" service; the
// generated password and the row itself also lived only in memory and were
// lost on a Velez restart. The fix stamps VERV_SERVICE + velez.pgaas labels
// at create, derives a stable per-name int64 id, and reads the row + password
// back from the running container. This suite asserts the chosen name
// round-trips through list, that credentials resolve, and that drop removes
// the instance.
type PgaasLifecycleSuite struct {
	suite.Suite

	plane Plane
}

func (s *PgaasLifecycleSuite) Test_PgaasLifecycle_HappyPath() {
	t := s.T()
	t.Parallel()

	ctx := t.Context()

	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	removePgaasInstance(dockerClient, pgaasLifecycleServiceName)
	t.Cleanup(func() { removePgaasInstance(dockerClient, pgaasLifecycleServiceName) })

	createReq := &velez_api.CreatePgInstance_Request{
		Name: pgaasLifecycleInstanceName,
	}

	createResp, err := env.PgaasClient().CreatePgInstance(ctx, createReq)
	require.NoError(t, err)
	require.Equal(t, pgaasLifecycleInstanceName, createResp.GetEntityId())
	require.Equal(t, jobs.CreatePgInstanceAction, createResp.GetAction())

	createTask := env.AwaitTask(t, createResp.GetEntityId(), createResp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, createTask.GetStatus(),
		"create_pg_instance task error: %s", createTask.GetError())

	instance := findPgInstance(t, env, pgaasLifecycleServiceName)
	require.NotNil(t, instance, "expected pg instance %q in ListPgInstances", pgaasLifecycleServiceName)
	require.Equal(t, pgaasLifecycleServiceName, instance.GetName())
	require.NotEqual(t, "velez", instance.GetName())
	require.Equal(t, "running", instance.GetStatus())
	require.NotNil(t, instance.ExposedPort, "expected a published host port in ListPgInstances")
	require.Equal(t, pgaasLifecycleInstanceName, listedServiceDisplayName(t, env, pgaasLifecycleServiceName))

	// Credentials resolve through the container-env read-through path - there
	// is no velez.secrets table in single-node mode.
	credsReq := newPgaasCredentialsRequest(pgaasLifecycleServiceName)

	credsCtx := withRequestHost(ctx, pgaasLifecycleRequestHost)

	credsResp, err := env.PgaasClient().GetPgInstanceCredentials(credsCtx, credsReq)
	require.NoError(t, err)
	require.NotEmpty(t, credsResp.GetPassword())
	require.NotEmpty(t, credsResp.GetDsn())
	require.Equal(t, instance.GetDbName(), credsResp.GetDbName())
	require.Equal(t, instance.GetUsername(), credsResp.GetUsername())

	requirePgaasConnections(t, instance, credsResp)

	dropReq := &velez_api.DropPgInstance_Request{Name: pgaasLifecycleServiceName}

	dropResp, err := env.PgaasClient().DropPgInstance(ctx, dropReq)
	require.NoError(t, err)
	require.Equal(t, pgaasLifecycleServiceName, dropResp.GetEntityId())
	require.Equal(t, jobs.DropPgInstanceAction, dropResp.GetAction())

	dropTask := env.AwaitTask(t, dropResp.GetEntityId(), dropResp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, dropTask.GetStatus(),
		"drop_pg_instance task error: %s", dropTask.GetError())

	dropped := findPgInstance(t, env, pgaasLifecycleServiceName)
	require.Nil(t, dropped, "pg instance still listed after drop")
}

func (s *PgaasLifecycleSuite) Test_PgaasLifecycle_MediumBoxResources() {
	t := s.T()

	const instanceName = "e2e-pgaas-medium-box"
	const serviceName = labels.PgaasNamePrefix + instanceName

	ctx := t.Context()
	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	removePgaasInstance(dockerClient, serviceName)
	t.Cleanup(func() { removePgaasInstance(dockerClient, serviceName) })

	createReq := newPgaasBoxRequest(instanceName, "medium")
	createResp, err := env.PgaasClient().CreatePgInstance(ctx, createReq)
	require.NoError(t, err)

	createTask := env.AwaitTask(t, createResp.GetEntityId(), createResp.GetAction())
	require.Equal(t, velez_api.TaskStatus_DONE, createTask.GetStatus(),
		"create_pg_instance task error: %s", createTask.GetError())

	inspected, err := dockerClient.ContainerInspect(ctx, serviceName)
	require.NoError(t, err)
	require.NotNil(t, inspected.HostConfig)
	resources := inspected.HostConfig.Resources
	assert.Equal(t, int64(1_000_000_000), resources.NanoCPUs, "medium box CPU limit")
	assert.Equal(t, int64(1<<30), resources.Memory, "medium box memory limit in bytes")
}

func Test_PgaasLifecycle(t *testing.T) {
	t.Parallel()
	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &PgaasLifecycleSuite{plane: plane}
	})
}

func newPgaasBoxRequest(name, box string) *velez_api.CreatePgInstance_Request {
	return &velez_api.CreatePgInstance_Request{Name: name, Box: &box}
}

func newPgaasCredentialsRequest(serviceName string) *velez_api.GetPgInstanceCredentials_Request {
	return &velez_api.GetPgInstanceCredentials_Request{Name: serviceName}
}

func withRequestHost(ctx context.Context, hostPort string) context.Context {
	md := metadata.Pairs("x-forwarded-host", hostPort)

	return metadata.NewOutgoingContext(ctx, md)
}

func requirePgaasConnections(
	t *testing.T, instance *velez_api.PgInstance, creds *velez_api.GetPgInstanceCredentials_Response,
) {
	t.Helper()

	inNetwork := creds.GetInNetwork()
	require.NotNil(t, inNetwork)
	require.Equal(t, creds.GetDsn(), inNetwork.GetDsn())
	require.Contains(t, inNetwork.GetDsn(), "@"+pgaasLifecycleServiceName+":5432/")
	require.NotContains(t, inNetwork.GetMaskedDsn(), creds.GetPassword())
	require.Contains(t, inNetwork.GetMaskedDsn(), "••••")

	external := creds.GetExternal()
	require.NotNil(t, external, "expected an external connection for a published port")
	require.Contains(t, external.GetDsn(), fmt.Sprintf(":%d/", instance.GetExposedPort()))
	require.Contains(t, external.GetDsn(), creds.GetPassword())
	require.NotContains(t, external.GetMaskedDsn(), creds.GetPassword())
	require.Contains(t, external.GetMaskedDsn(), "••••")
	require.Contains(t, external.GetMaskedDsn(), fmt.Sprintf(":%d/", instance.GetExposedPort()))
}

// findPgInstance returns the listed pg instance with the given name, or nil.
func findPgInstance(t *testing.T, env *TestEnvironment, name string) *velez_api.PgInstance {
	t.Helper()

	listReq := &velez_api.ListPgInstances_Request{}

	listResp, err := env.PgaasClient().ListPgInstances(t.Context(), listReq)
	require.NoError(t, err)

	for _, pg := range listResp.GetInstances() {
		if pg.GetName() == name {
			return pg
		}
	}

	return nil
}

// removePgaasInstance force-removes the named pg instance container and
// its per-instance data volume (pgaas.pgVolumeName is "<service name>-data"),
// ignoring "no such container/volume".
func removePgaasInstance(dockerClient client.APIClient, serviceName string) {
	ctx := context.Background()
	removeOpts := container.RemoveOptions{Force: true}

	_ = dockerClient.ContainerRemove(ctx, serviceName, removeOpts)
	_ = dockerClient.VolumeRemove(ctx, serviceName+"-data", true)
}

//nolint:tparallel // Mode subtests share one backend and its configured port pool.
func (s *PgaasLifecycleSuite) Test_PgaasLifecycle_Publishing() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	explicit := uint32(env.Cfg.Environment.AvailablePorts[0]) //nolint:gosec

	for _, tc := range publishingCases(explicit) {
		t.Run(tc.name, func(t *testing.T) {
			name := publishingInstanceName("pg-pub", s.plane.Mode, tc.name)
			serviceName := labels.PgaasNamePrefix + name

			t.Cleanup(func() { removePgaasInstance(env.DockerClient(), serviceName) })

			req := &velez_api.CreatePgInstance_Request{
				Name: name, IsPortPublished: proto.Bool(tc.isPublished), ExposeToPort: tc.requested,
			}
			task := createPublishingPg(t, env, req)
			require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())
			requirePublishingBinding(t, env, serviceName, pgaasPublishingContainerPort, tc)

			credsReq := newPgaasCredentialsRequest(serviceName)
			ctx := withRequestHost(t.Context(), pgaasLifecycleRequestHost)

			creds, err := env.PgaasClient().GetPgInstanceCredentials(ctx, credsReq)
			require.NoError(t, err)
			require.Equal(t, tc.isPublished, creds.GetExternal() != nil)
			require.Contains(t, creds.GetInNetwork().GetDsn(), "@"+serviceName+":5432/")

			db := openPostgresViaDind(t, creds.GetInNetwork().GetDsn(), env.DindDialContext)
			require.NoError(t, db.PingContext(t.Context()))
		})
	}
}

func (s *PgaasLifecycleSuite) Test_PgaasLifecycle_PublishingErrorsAllowRetry() {
	t := s.T()
	t.Parallel()

	name := publishingInstanceName("pg-retry", s.plane.Mode, "off")
	serviceName := labels.PgaasNamePrefix + name

	var env *TestEnvironment

	if s.plane.Mode == ModeCluster {
		env, _ = enableStatefullPgUnderDind(t, s.plane, pgaasPublishingClusterSuffix)
	} else {
		env = s.plane.NewEnvironment(t)
	}

	pool := env.Cfg.Environment.AvailablePorts

	t.Cleanup(func() { removePgaasInstance(env.DockerClient(), serviceName) })

	req := &velez_api.CreatePgInstance_Request{
		Name: name, IsPortPublished: proto.Bool(false), ExposeToPort: proto.Uint32(5432),
	}

	_, err := env.PgaasClient().CreatePgInstance(t.Context(), req)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.ErrorContains(t, err, "Port must be empty when exposure is disabled")

	req.IsPortPublished = proto.Bool(true)
	req.ExposeToPort = proto.Uint32(65536)

	_, err = env.PgaasClient().CreatePgInstance(t.Context(), req)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.ErrorContains(t, err, "Enter a whole port from 1 to 65535")

	req.ExposeToPort = proto.Uint32(1)
	requireFailedPublishingPg(t, env, req, "Port 1 is outside the configured port pool")

	rawFixture := bindPublishingFixture(t, env, name+"-bind", pool[0])

	req.ExposeToPort = proto.Uint32(uint32(pool[0])) //nolint:gosec
	requireFailedPublishingPg(t, env, req, fmt.Sprintf("Port %d is already in use", pool[0]))

	remove := container.RemoveOptions{Force: true}

	err = env.DockerClient().ContainerRemove(t.Context(), rawFixture, remove)
	require.NoError(t, err)

	consumePublishingPool(t, env, name+"-pool", pool)
	requireFailedPublishingPg(t, env, req, fmt.Sprintf("Port %d is already in use", pool[0]))

	req.ExposeToPort = nil
	requireFailedPublishingPg(t, env, req, "No ports are available for automatic selection")

	req.IsPortPublished = proto.Bool(false)

	task := createPublishingPg(t, env, req)
	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(), task.GetError())
	requirePublishingBinding(t, env, serviceName, pgaasPublishingContainerPort, publishingCase{})

	credsReq := newPgaasCredentialsRequest(serviceName)
	ctx := withRequestHost(t.Context(), pgaasLifecycleRequestHost)
	creds, err := env.PgaasClient().GetPgInstanceCredentials(ctx, credsReq)
	require.NoError(t, err)

	db := openPostgresViaDind(t, creds.GetInNetwork().GetDsn(), env.DindDialContext)
	require.NoError(t, db.PingContext(t.Context()))
}

func createPublishingPg(
	t *testing.T, env *TestEnvironment, req *velez_api.CreatePgInstance_Request,
) *velez_api.TaskStatus {
	t.Helper()

	resp, err := env.PgaasClient().CreatePgInstance(t.Context(), req)
	require.NoError(t, err)

	return env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
}

func requireFailedPublishingPg(
	t *testing.T, env *TestEnvironment, req *velez_api.CreatePgInstance_Request, message string,
) {
	t.Helper()

	task := createPublishingPg(t, env, req)
	require.Equal(t, velez_api.TaskStatus_FAILED, task.GetStatus(), task.GetError())
	require.Contains(t, task.GetError(), message)
}

func consumePublishingPool(t *testing.T, env *TestEnvironment, name string, pool []int) {
	t.Helper()

	settings := &velez_api.Container_Settings{}

	for _, port := range pool {
		portNumber := uint32(port) //nolint:gosec
		bind := &velez_api.Port{ServicePortNumber: portNumber, ExposedTo: &portNumber, Protocol: velez_api.Port_tcp}

		settings.Ports = append(settings.Ports, bind)
	}

	req := &velez_api.CreateSmerd_Request{
		Name: name, ImageName: HelloWorldAppImage, IgnoreConfig: true, Settings: settings,
	}
	env.CreateSmerd(t, req)
}

func bindPublishingFixture(t *testing.T, env *TestEnvironment, name string, port int) string {
	t.Helper()

	cfg := &container.Config{
		Image:        os.Getenv(envVelezImage),
		Entrypoint:   []string{publishingFixtureEntryPoint},
		Cmd:          []string{"300"},
		ExposedPorts: nat.PortSet{pgaasPublishingContainerPort: {}},
	}
	host := &container.HostConfig{
		PortBindings: nat.PortMap{pgaasPublishingContainerPort: {{HostPort: strconv.Itoa(port)}}},
	}

	docker := env.DockerClient()
	fixture, err := docker.ContainerCreate(t.Context(), cfg, host, nil, nil, name)
	require.NoError(t, err)

	remove := container.RemoveOptions{Force: true}

	t.Cleanup(func() { _ = docker.ContainerRemove(context.Background(), fixture.ID, remove) })

	start := container.StartOptions{}
	require.NoError(t, docker.ContainerStart(t.Context(), fixture.ID, start))

	info := inspectContainer(t, env, fixture.ID)
	require.NotEmpty(t, info.NetworkSettings.Ports[pgaasPublishingContainerPort])
	require.Equal(t, strconv.Itoa(port), info.NetworkSettings.Ports[pgaasPublishingContainerPort][0].HostPort)

	return fixture.ID
}
