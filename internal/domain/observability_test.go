package domain_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
)

func TestLogScrapePolicy_PrecedenceAndDefault(t *testing.T) {
	t.Parallel()

	policy := domain.LogScrapePolicy{}
	require.True(t, policy.IsScrapeByDefault())
	require.True(t, policy.ShouldScrape("svc-a", "container-a"))

	deny := domain.WithServiceLogScrape(policy, "svc-a", false)
	require.False(t, deny.ShouldScrape("svc-a", "container-a"))
	require.True(t, policy.ShouldScrape("svc-a", "container-a"), "input policy must not be mutated")

	// Explicit allow beats deny? Deny must win per contract (deny > allow).
	conflicting := domain.LogScrapePolicy{Allow: []string{"svc-a"}, Deny: []string{"svc-a"}}
	require.False(t, conflicting.ShouldScrape("svc-a", "other"))

	f := false
	onlySelected := domain.LogScrapePolicy{ScrapeByDefault: &f, Allow: []string{"svc-b"}}
	require.True(t, onlySelected.ShouldScrape("svc-b", "c2"))
	require.False(t, onlySelected.ShouldScrape("svc-c", "c3"), "new containers ignored when default false")

	enabled := domain.WithServiceLogScrape(onlySelected, "svc-c", true)
	require.True(t, enabled.ShouldScrape("svc-c", "c3"))
	require.True(t, onlySelected.ShouldScrape("svc-c", "c3") == false)
}

func TestBuildExploreURLTemplate_RoundTripJSONAndSubstitution(t *testing.T) {
	t.Parallel()

	for _, tmpl := range []string{
		domain.BuildLokiExploreURLTemplate("loki"),
		domain.BuildTempoTraceQLURLTemplate("tempo"),
	} {
		require.Contains(t, tmpl, "{{service}}")

		substituted := strings.ReplaceAll(tmpl, "{{service}}", url.QueryEscape("grafana_my-service"))
		parsed, err := url.Parse(substituted)
		require.NoError(t, err)

		left := parsed.Query().Get("left")
		require.NotEmpty(t, left, "left query parameter must decode from URL")

		var decoded map[string]any

		err = json.Unmarshal([]byte(left), &decoded)
		require.NoError(t, err, "left must be valid JSON: %s", left)

		require.Contains(t, left, "grafana_my-service")
	}
}

func TestObservabilityServiceNames(t *testing.T) {
	t.Parallel()

	name, err := domain.GrafanaServiceName("main")
	require.NoError(t, err)
	require.Equal(t, "grafana_main", name)

	name, err = domain.GrafanaServiceName("grafana_main")
	require.NoError(t, err)
	require.Equal(t, "grafana_main", name)

	_, err = domain.VictoriaMetricsServiceName("bad name!")
	require.Error(t, err)

	cfg := domain.DefaultObservabilityConfig()
	require.True(t, cfg.LogScrape.IsScrapeByDefault())
	require.NotEmpty(t, cfg.MetricsTemplates.DefaultURL)
	require.NotEmpty(t, cfg.MetricsTemplates.TypeOverrides[domain.LabelServicePgaas])
}
