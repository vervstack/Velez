package container_manager

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func Test_ClickhouseOnboardingPatternAndServiceType(t *testing.T) {
	t.Parallel()

	summary := container.Summary{Image: "clickhouse/clickhouse-server:25.3", State: container.StateRunning}
	require.Equal(t, "clickhouse", onboardingServiceType(summary, false))
	require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE, suggestedPattern(summary.Image))

	regSummary := container.Summary{Image: "registry.local/team/clickhouse-server:25.3", State: container.StateRunning}
	require.Equal(t, "clickhouse", onboardingServiceType(regSummary, false))
	require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE, suggestedPattern(regSummary.Image))

	linkedSummary := summary

	linkedSummary.Labels = map[string]string{labels.VervServiceLabel: "clickhouse_linked"}
	require.Empty(t, onboardingServiceType(linkedSummary, false))

	sidecarImage := container.Summary{Image: "tailscale/tailscale:latest", State: container.StateRunning}
	require.NotEqual(t, "clickhouse", onboardingServiceType(sidecarImage, false))

	previewReq := &velez_api.PreviewRegisterContainer_Request{
		RegisterRequest: &velez_api.RegisterContainer_Request{
			Pattern: &velez_api.RegisterContainer_Request_Clickhouse{
				Clickhouse: &velez_api.RegisterContainer_Request_ClickhousePattern{InstanceName: "demo"},
			},
		},
	}
	require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_CLICKHOUSE, previewPattern(previewReq))
}
