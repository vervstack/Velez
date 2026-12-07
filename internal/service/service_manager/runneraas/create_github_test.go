package runneraas

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
)

const (
	testRegistrationToken = "AAD2M2R7abcdefghijklmnopqrstuvw"
)

func newGithubAdoptRunnerReq() domain.CreateRunnerReq {
	req := newGithubRunnerReq()

	req.AccessToken = testRegistrationToken

	return req
}

func Test_CreateRunner_Github_AdoptsRegistrationTokenWithoutMinting(t *testing.T) {
	seeder := &fakeSeeder{}
	engine := &fakeEngine{}
	store := newFakeSecrets()
	svc := newTestService(seeder, engine, store)

	err := svc.CreateRunner(t.Context(), newGithubAdoptRunnerReq())
	require.NoError(t, err)

	// Nothing was minted or verified outside the task.
	require.Empty(t, seeder.createCalls)
	require.Empty(t, seeder.verifyCalls)

	require.Len(t, engine.enqueued, 1)

	payload, ok := engine.enqueued[0].(*velez_api.CreateRunnerTaskPayload)
	require.True(t, ok)

	// The token leaves the request payload and seeds the registration-token
	// path instead, so mintRunnerTokenJob skips minting and stores it as-is.
	require.Empty(t, payload.GetRequest().GetGithub().GetAccessToken())
	require.Equal(t, testRegistrationToken, payload.GetRegistrationToken())
}
