package velez_api_impl

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	testOldSmerdID = "old-test-id"
	testNewSmerdID = "new-test-id"
	testEnvName    = "env"
)

var errTestSmerdNotFound = errors.New("test smerd not found")

type mapSmerdInspector map[string]*velez_api.Smerd

func (m mapSmerdInspector) InspectSmerd(_ context.Context, _, id string) (*velez_api.Smerd, error) {
	s, ok := m[id]
	if !ok {
		return nil, errTestSmerdNotFound
	}

	return s, nil
}

func Test_inspectCreatedSmerd(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	byName := &velez_api.Smerd{Uuid: testNewSmerdID, Name: testSvcName, Status: velez_api.Smerd_running}
	runningByID := &velez_api.Smerd{Uuid: testOldSmerdID, Name: testSvcName, Status: velez_api.Smerd_running}
	pausedByID := &velez_api.Smerd{Uuid: testOldSmerdID, Name: testSvcName, Status: velez_api.Smerd_paused}

	t.Run("prefers current name when original ID already dropped", func(t *testing.T) {
		t.Parallel()

		inspector := mapSmerdInspector{testSvcName: byName}
		got, err := inspectCreatedSmerd(ctx, inspector, testEnvName, testSvcName, testOldSmerdID)
		require.NoError(t, err)
		require.Equal(t, testNewSmerdID, got.GetUuid())
	})

	t.Run("prefers running name over paused original ID", func(t *testing.T) {
		t.Parallel()

		inspector := mapSmerdInspector{testSvcName: byName, testOldSmerdID: pausedByID}
		got, err := inspectCreatedSmerd(ctx, inspector, testEnvName, testSvcName, testOldSmerdID)
		require.NoError(t, err)
		require.Equal(t, testNewSmerdID, got.GetUuid())
	})

	t.Run("falls back to recorded ID while name lookup misses mid-rename", func(t *testing.T) {
		t.Parallel()

		inspector := mapSmerdInspector{testOldSmerdID: runningByID}
		got, err := inspectCreatedSmerd(ctx, inspector, testEnvName, testSvcName, testOldSmerdID)
		require.NoError(t, err)
		require.Equal(t, testOldSmerdID, got.GetUuid())
	})

	t.Run("returns error when both miss", func(t *testing.T) {
		t.Parallel()

		inspector := mapSmerdInspector{}
		_, err := inspectCreatedSmerd(ctx, inspector, testEnvName, testSvcName, testOldSmerdID)
		require.Error(t, err)
	})
}
