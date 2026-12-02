//go:build e2e_full

package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/postgres"
	"go.vervstack.ru/Velez/tests/test_helper"
)

func Test_ListOnboardingCandidates_RegisterPostgres(t *testing.T) {
	t.Parallel()

	env := Planes[0].NewEnvironment(t)
	containerName, serviceName := pgRegNames("onboarding")
	port := acquireClusterPgPort(t)
	foreign := startForeignPg(t, env, containerName, port, true)
	db := openDindPg(t, port, pgRegUser, pgRegPassword, pgRegDbName)
	awaitPgReady(t, db)

	candidates := listOnboardingCandidates(t, env)
	candidate := requireOnboardingCandidate(t, candidates, foreign.id)
	require.Equal(t, "postgres", candidate.GetServiceType())
	require.Equal(t, environments.DefaultEnvironmentName, candidate.GetEnvironment())
	require.Equal(t, containerName, candidate.GetContainerName())
	require.Equal(t, PostgresImage, candidate.GetImage())

	registerReq := newPgRegisterRequest(foreign.id, serviceName, nil, nil)

	registerReq.Environment = candidate.GetEnvironment()
	registerReq.KeepPortMapping = true

	requireRegisterDone(t, env, registerReq)

	for _, listed := range listOnboardingCandidates(t, env) {
		require.NotEqual(t, foreign.id, listed.GetContainerId())
		require.NotEqual(t, containerName, listed.GetContainerName())
	}

	missingReq := newPgRegisterRequest("no-such-container-id", serviceName+"_missing", nil, nil)

	missingReq.Environment = candidate.GetEnvironment()

	response := registerContainer(t, env, missingReq)
	task := awaitRegisterTask(t, env, response)

	require.Equal(t, velez_api.TaskStatus_FAILED, task.GetStatus())
	require.Contains(t, task.GetError(), "This container is no longer eligible for onboarding")
}

func verifyOnboardingAcrossNodes(t *testing.T, address string, nodeA, nodeB *postgres.Storage) {
	t.Helper()

	err := nodeA.Nodes().InitNode(t.Context(), "")
	require.NoError(t, err)

	err = nodeB.Nodes().InitNode(t.Context(), "")
	require.NoError(t, err)

	daemon, err := transferDaemonFor(t)
	require.NoError(t, err)

	stateA := onboardingNodeState(t, vcnStorageDsn(address, vcnStorageNodeA))
	stateB := onboardingNodeState(t, vcnStorageDsn(address, vcnStorageNodeB))

	envA := Planes[1].NewEnvironment(t, stateA)
	envB := Planes[1].NewEnvironment(t, stateB, WithManagedDaemon(daemon))

	localId := startForeignPgWithoutPort(t, envA, test_helper.UniqueName(t, "local-postgres"))

	err = copyTransferImage(t.Context(), envA.DockerClient(), daemon.client, PostgresImage)
	require.NoError(t, err)

	remoteId := startForeignPgWithoutPort(t, envB, test_helper.UniqueName(t, "remote-postgres"))

	candidates := listOnboardingCandidates(t, envA)
	local := requireOnboardingCandidate(t, candidates, localId)
	require.Equal(t, vcnStorageNodeA, local.GetNodeName())

	remote := requireOnboardingCandidate(t, candidates, remoteId)
	require.Equal(t, vcnStorageNodeB, remote.GetNodeName())
	require.Equal(t, "postgres", remote.GetServiceType())
	require.Equal(t, environments.DefaultEnvironmentName, remote.GetEnvironment())
}

func onboardingNodeState(t *testing.T, dsn string) TestEnvOpt {
	t.Helper()

	return WithState(t, func(state *local_state.State) {
		state.ClusterState.PgNodeDsn = dsn
	})
}

func requireOnboardingCandidate(
	t *testing.T, candidates []*velez_api.OnboardingCandidate, containerId string,
) *velez_api.OnboardingCandidate {
	t.Helper()

	var match *velez_api.OnboardingCandidate

	for _, candidate := range candidates {
		if candidate.GetContainerId() == containerId {
			require.Nil(t, match, "duplicate onboarding candidate for %s", containerId)

			match = candidate
		}
	}

	require.NotNil(t, match, "onboarding candidate %s is missing", containerId)

	return match
}

func listOnboardingCandidates(t *testing.T, env *TestEnvironment) []*velez_api.OnboardingCandidate {
	t.Helper()

	req := &velez_api.ListOnboardingCandidates_Request{}
	response, err := env.ServiceApiClient().ListOnboardingCandidates(t.Context(), req)
	require.NoError(t, err)

	return response.GetCandidates()
}
