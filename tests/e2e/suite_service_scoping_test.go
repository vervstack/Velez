//go:build e2e_full

package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

type ServiceScopingSuite struct {
	suite.Suite

	plane Plane
}

const (
	// A non-empty suffix makes
	// the suffixed and bare forms of a container name identical, which would
	// hide a real suffix-handling bug behind a passing test.
	serviceScopingSuffix = "e2esvcprod"

	// Container names double as Docker hostnames (64-char cap), so these stay
	// short and suite-unique.
	// Each test method that creates a smerd gets its own name here - reusing
	// one across methods made two of them race to create the identically-named
	// container once both ran with t.Parallel() (see the git history of this
	// file for the collision it caused).
	serviceScopingStopName    = "e2e_svc_stop"
	serviceScopingRestartName = "e2e_svc_restart"
)

// newServiceScopingRequest builds a hello-world container request.
func newServiceScopingRequest(name string) *velez_api.CreateSmerd_Request {
	return &velez_api.CreateSmerd_Request{
		Name:         name,
		ImageName:    HelloWorldAppImage,
		IgnoreConfig: true,
	}
}

// containerRunning takes t explicitly rather than calling s.T() internally:
// this suite's methods run in parallel and share one suite receiver, so a
// helper reading s.T() after t.Parallel() resumes can race and pick up a
// different, already-finished sibling's *testing.T (surfacing as a spurious
// "context canceled" from that sibling's cancelled context).
func (s *ServiceScopingSuite) containerRunning(t *testing.T, env *TestEnvironment, id string) bool {
	t.Helper()

	inspected, err := env.DockerClient().ContainerInspect(t.Context(), id)
	require.NoError(t, err)

	return inspected.State.Running
}

// StopService must stop the container in the default environment.
func (s *ServiceScopingSuite) Test_StopService_ScopedToEnvironment_StopsOwnContainer() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t,
		WithContainerSuffix(serviceScopingSuffix))

	createReq := newServiceScopingRequest(serviceScopingStopName)

	created := env.CreateSmerd(t, createReq)
	require.Equal(t, velez_api.Smerd_running, created.GetStatus())

	stopReq := &velez_api.StopService_Request{
		Name: serviceScopingStopName,
	}

	_, err := env.ServiceApiClient().StopService(t.Context(), stopReq)
	require.NoError(t, err)

	require.False(t, s.containerRunning(t, env, created.GetUuid()),
		"StopService must stop the container")
}

// RestartService must leave the container running.
func (s *ServiceScopingSuite) Test_RestartService_ScopedToEnvironment_RestartsOwnContainer() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t,
		WithContainerSuffix(serviceScopingSuffix))

	createReq := newServiceScopingRequest(serviceScopingRestartName)

	created := env.CreateSmerd(t, createReq)
	require.Equal(t, velez_api.Smerd_running, created.GetStatus())

	restartReq := &velez_api.RestartService_Request{
		Name: serviceScopingRestartName,
	}

	_, err := env.ServiceApiClient().RestartService(t.Context(), restartReq)
	require.NoError(t, err)

	require.True(t, s.containerRunning(t, env, created.GetUuid()),
		"RestartService must leave the container running")
}

func Test_ServiceScoping(t *testing.T) {
	t.Parallel()
	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &ServiceScopingSuite{plane: plane}
	})
}
