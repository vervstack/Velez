package onboarding

import (
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func Test_MergeCandidates(t *testing.T) {
	t.Parallel()

	nodeA := &velez_api.OnboardingCandidate{
		ContainerId: "id", ContainerName: "db", NodeName: "a", Environment: environments.DefaultEnvironmentName,
	}
	nodeB := &velez_api.OnboardingCandidate{
		ContainerId: "id", ContainerName: "db", NodeName: "b", Environment: environments.DefaultEnvironmentName,
	}
	nodeC := &velez_api.OnboardingCandidate{
		ContainerId: "id", ContainerName: "db", NodeName: "c", Environment: environments.DefaultEnvironmentName,
	}
	nodeARegistry := &velez_api.OnboardingCandidate{
		ContainerId: "other", ContainerName: "registry", NodeName: "a", Environment: "DEV",
	}

	results := [][]container_manager.OnboardingCandidate{
		{{Daemon: "tcp://shared:2375", Container: nodeB}},
		{
			{Daemon: "tcp://shared:2375", Container: nodeA},
			{Daemon: "node:a", Container: nodeARegistry},
		},
		{{Daemon: "node:c", Container: nodeC}},
	}
	want := []*velez_api.OnboardingCandidate{nodeARegistry, nodeB, nodeC}

	require.Equal(t, want, mergeCandidates(results))
}
