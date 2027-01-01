package observability

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	testSvcProd          = "svc-prod"
	testSvcOther         = "svc.other"
	testContainerName    = "velez_container_1"
	testOnlyContainer    = "only_container"
	testBothName         = "both_name"
	testRegexPlus        = "a+b"
	testRegexDeny        = "deny.*+$"
	testAlloyContainer   = "velez_observability_alloy_helper"
	testCadContainer     = "cAdvisor_helper"
	testSpecialRegexName = "svc.1+x(y)"
	dockerContainerMeta  = "__meta_docker_container_name"
)

func Test_LogScrapeRelabelRules_ParityWithDomainShouldScrape(t *testing.T) {
	t.Parallel()

	trueVal := true
	falseVal := false

	policies := []domain.LogScrapePolicy{
		{},
		{ScrapeByDefault: &trueVal},
		{ScrapeByDefault: &falseVal},
		{
			ScrapeByDefault: &trueVal,
			Deny:            []string{testSvcOther, testContainerName},
		},
		{
			ScrapeByDefault: &falseVal,
			Allow:           []string{testSvcProd, "allowed+char(1).x", testOnlyContainer},
			Deny:            []string{testSvcOther},
		},
		{
			// deny overlaps allow -> deny must win.
			ScrapeByDefault: &falseVal,
			Allow:           []string{testSvcProd, testBothName, testContainerName},
			Deny:            []string{testSvcProd, testContainerName},
		},
		{
			// regex special characters must be literal exact matches, never substrings.
			ScrapeByDefault: &falseVal,
			Allow:           []string{testSpecialRegexName, testRegexPlus},
			Deny:            []string{testRegexDeny},
		},
	}

	type containerCase struct {
		name     string
		svcLabel string
	}

	cases := []containerCase{
		{"plain_container", testSvcProd},
		{"plain_container", testSvcOther},
		{testOnlyContainer, ""},
		{testOnlyContainer, testSvcOther},
		{testBothName, testBothName},
		{"allowed+char(1).x", ""},
		{"allowedXchar(1).x", ""},
		{testSpecialRegexName, testSpecialRegexName},
		{"svcX1+x(y)", "svcX1+x(y)"},
		{testRegexPlus, testRegexPlus},
		{"aab", testRegexPlus},
		{testRegexDeny, testRegexDeny},
		{testAlloyContainer, testSvcProd},
		{testCadContainer, testSvcProd},
	}

	for pi, policy := range policies {
		allowBefore := slices.Clone(policy.Allow)
		denyBefore := slices.Clone(policy.Deny)

		rules := BuildLogScrapeRules(policy)
		require.Equal(t, allowBefore, policy.Allow, "policy allow slice mutated")
		require.Equal(t, denyBefore, policy.Deny, "policy deny slice mutated")

		for _, cc := range cases {
			lbls := map[string]string{dockerContainerMeta: "/" + cc.name}
			if cc.svcLabel != "" {
				lbls[dockerLabelPrefix+labelSuffix(labels.VervServiceLabel)] = cc.svcLabel
			}

			switch cc.name {
			case testAlloyContainer:
				lbls[dockerLabelPrefix+labelSuffix(labels.AlloyCollectorLabel)] = trueLabelValue
			case testCadContainer:
				lbls[dockerLabelPrefix+labelSuffix(cadvisorLabel)] = trueLabelValue
			}

			out, keep := simulateRelabelRules(rules, lbls)

			expectedKeep := policy.ShouldScrape(cc.svcLabel, cc.name)
			isSpecialDrop := cc.name == testAlloyContainer || cc.name == testCadContainer

			if isSpecialDrop {
				expectedKeep = false
			}

			require.Equal(t, expectedKeep, keep, "policy #%d container %s service %q", pi, cc.name, cc.svcLabel)
			require.False(t, isSpecialDrop && keep)

			if keep {
				expectedService := cc.svcLabel
				if expectedService == "" {
					expectedService = cc.name
				}

				require.Equal(t, expectedService, out["service"])
				require.Equal(t, cc.name, out["container"])
			}
		}
	}
}

func Test_LogScrapeRelabelRules_AlloyLabelNaming(t *testing.T) {
	t.Parallel()
	require.Equal(t, "VERV_SERVICE", labelSuffix(labels.VervServiceLabel))

	rules := BuildLogScrapeRules(domain.LogScrapePolicy{})

	var hasDropAlloy, hasDropCadvisor bool

	for _, r := range rules {
		if r.Action != relabelActionDrop || len(r.SourceLabels) != 1 {
			continue
		}

		switch r.SourceLabels[0] {
		case "__meta_docker_container_label_velez_observability_alloy":
			hasDropAlloy = true
		case "__meta_docker_container_label_velez_observability_cadvisor":
			hasDropCadvisor = true
		}
	}

	require.True(t, hasDropAlloy)
	require.True(t, hasDropCadvisor)
}

func Test_RenderAlloyConfig_DeterministicAndEndpoints(t *testing.T) {
	t.Parallel()

	in := AlloyRenderInput{
		Config: domain.ObservabilityConfig{
			LogScrape: domain.LogScrapePolicy{Deny: []string{"bad"}},
		},
		LokiPushURL:         "http://loki.local:3100",
		VictoriaMetricsURL:  "http://vm.local:8428/",
		TempoOTLPEndpoint:   "http://tempo.local:4317",
		CadvisorTarget:      "10.0.0.9:8080",
		ExtraMetricsTargets: []AlloyScrapeTarget{{Address: "10.0.0.2:9100", Service: "b_svc"}},
	}

	first := RenderAlloyConfig(in)
	second := RenderAlloyConfig(in)
	require.Equal(t, first, second, "render must be byte-stable")
	require.Contains(t, first, `url = "http://loki.local:3100/loki/api/v1/push"`)
	require.Contains(t, first, `url = "http://vm.local:8428/api/v1/write"`)
	require.Contains(t, first, `endpoint = "tempo.local:4317"`)
	require.NotContains(t, first, "tempo.local:3200")
	require.Contains(t, first, `endpoint = "0.0.0.0:4317"`)
	require.Contains(t, first, `endpoint = "0.0.0.0:4318"`)
	require.Contains(t, first, "prometheus.scrape \"cadvisor\"")
	require.Contains(t, first, "container_label_VERV_SERVICE")
	require.Contains(t, first, `"__meta_docker_container_name"`)

	// Already-suffixed URLs must not double-append paths.
	fullSuffix := RenderAlloyConfig(AlloyRenderInput{
		LokiPushURL:        "http://loki.local:3100/loki/api/v1/push",
		VictoriaMetricsURL: "http://vm.local:8428/api/v1/write",
	})
	require.Contains(t, fullSuffix, `url = "http://loki.local:3100/loki/api/v1/push"`)
	require.NotContains(t, fullSuffix, "/loki/api/v1/push/loki/api/v1/push")
	require.NotContains(t, fullSuffix, "/api/v1/write/api/v1/write")

	// Empty endpoints omit pipelines entirely.
	emptyCfg := RenderAlloyConfig(AlloyRenderInput{})
	require.NotContains(t, emptyCfg, "loki.source.docker")
	require.NotContains(t, emptyCfg, "prometheus.scrape")
	require.NotContains(t, emptyCfg, "otelcol.")
	require.NotContains(t, emptyCfg, "4317")
}

func Test_MetricsRelabelRules_PortAndPathRewrite(t *testing.T) {
	t.Parallel()

	rules := metricsRelabelRules()

	in := map[string]string{
		internalAddressLabel: "172.20.0.5:9100",
		dockerLabelPrefix + labelSuffix(labels.MetricsPortLabel): "9187",
		dockerLabelPrefix + labelSuffix(labels.MetricsPathLabel): "/custom-metrics",
		dockerLabelPrefix + labelSuffix(labels.VervServiceLabel): testSvcProd,
	}

	out, keep := simulateRelabelRules(rules, in)
	require.True(t, keep)
	require.Equal(t, "172.20.0.5:9187", out[internalAddressLabel])
	require.Equal(t, "/custom-metrics", out[internalMetricsPathLabel])
	require.Equal(t, testSvcProd, out[labelServiceKey])

	noMetrics := map[string]string{internalAddressLabel: "172.20.0.6:9100"}

	_, keep = simulateRelabelRules(rules, noMetrics)
	require.False(t, keep)

	exporterLabels := map[string]string{
		internalAddressLabel: "172.20.0.7:9187",
		dockerLabelPrefix + labelSuffix(labels.MetricsPortLabel): "9187",
		dockerLabelPrefix + labelSuffix(exporterForLabel):        "pgaas_main_db",
	}

	out, keep = simulateRelabelRules(rules, exporterLabels)
	require.True(t, keep)
	require.Equal(t, "pgaas_main_db", out[labelServiceKey])
	require.Equal(t, defaultMetricsPath, out[internalMetricsPathLabel])
}
