package selfswap

import (
	"net/http"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"
)

const (
	oldContainerIdForTest = "old-id"
	probeAction           = "probe"
	promoteAction         = "promote"
	rollbackAction        = "rollback"
)

func Test_AutoUpgrade_HealthDecision(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		status    int
		body      string
		wantReady bool
		wantCalls []string
	}{
		{
			name:      "healthy API promotes replacement",
			status:    http.StatusOK,
			body:      `{"version":"v1.2.3"}`,
			wantReady: true,
			wantCalls: []string{probeAction, promoteAction},
		},
		{
			name:      "protected API promotes replacement",
			status:    http.StatusForbidden,
			body:      `{"code":7,"message":"no auth header"}`,
			wantReady: true,
			wantCalls: []string{probeAction, promoteAction},
		},
		{
			name:      "failed health rolls back",
			status:    http.StatusServiceUnavailable,
			wantCalls: []string{probeAction, rollbackAction},
		},
		{
			name:      "unrelated HTTP response rolls back",
			status:    http.StatusOK,
			body:      "<html>ok</html>",
			wantCalls: []string{probeAction, rollbackAction},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var calls []string

			err := settleAutoUpgrade(func() error {
				calls = append(calls, probeAction)

				if !isVelezVersionResponse(tc.status, strings.NewReader(tc.body)) {
					return http.ErrHandlerTimeout
				}

				return nil
			}, func() error {
				calls = append(calls, promoteAction)

				return nil
			}, func() error {
				calls = append(calls, rollbackAction)

				return nil
			})

			require.Equal(t, tc.wantCalls, calls)

			if tc.wantReady {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, http.ErrHandlerTimeout)
			}
		})
	}
}

func Test_AutoUpgrade_GuardsReservedContainerNames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		reserved  string
		foundName string
		status    string
		wantBlock bool
	}{
		{"running supervisor", autoSupervisorName, autoSupervisorName, container.StateRunning, true},
		{"created supervisor owns reservation", autoSupervisorName, autoSupervisorName, container.StateCreated, true},
		{"existing replacement", autoReplacementName, autoReplacementName, container.StateExited, true},
		{"uncollected backup", autoBackupName, autoBackupName, container.StateExited, true},
		{"similar container", autoReplacementName, autoReplacementName + "-helper", container.StateRunning, false},
		{"active manual swapper", SwapperContainerName, SwapperContainerName, container.StateRunning, true},
		{"finished manual swapper", SwapperContainerName, SwapperContainerName, container.StateExited, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			found := autoTestContainer(tc.foundName, tc.status)

			require.Equal(t, tc.wantBlock, blocksAutoUpgrade(tc.reserved, found))
		})
	}
}

func Test_AutoUpgrade_CleanupMatchesStoppedPredecessor(t *testing.T) {
	t.Parallel()

	backup := autoTestContainer(autoBackupName, container.StateExited)
	running := autoTestContainer(autoBackupName, container.StateRunning)

	require.True(t, isAutoBackup(oldContainerIdForTest, backup))
	require.False(t, isAutoBackup("another-id", backup))
	require.False(t, isAutoBackup(oldContainerIdForTest, running))
}

func autoTestContainer(name, status string) container.InspectResponse {
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:    oldContainerIdForTest,
			Name:  "/" + name,
			State: &container.State{Status: status},
		},
	}
}
