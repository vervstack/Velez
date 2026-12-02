package jobs

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
)

func Test_DiscoverOnboardingCandidatesPayload_RoundTrip(t *testing.T) {
	t.Parallel()

	payload := DiscoverOnboardingCandidatesPayload{
		NodeName: "node-a",
		Candidates: []container_manager.OnboardingCandidate{{
			Daemon: "tcp://docker:2375",
			Container: &velez_api.OnboardingCandidate{
				ContainerId: "web-id", ContainerName: "web", Image: "nginx:alpine",
				NodeName: "node-a", Environment: "PROD", ServiceType: "webserver",
			},
		}},
	}

	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"node_name":"node-a"`)

	var decoded DiscoverOnboardingCandidatesPayload

	err = json.Unmarshal(raw, &decoded)
	require.NoError(t, err)
	require.Equal(t, payload, decoded)
}
