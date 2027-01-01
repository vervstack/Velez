package observability_config

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/domain"
)

const (
	localSvcA    = "svc_a"
	localSvcB    = "svc_b"
	localMutated = "mutated"
)

func Test_LocalObservabilityStorage_SurvivesRestartAndNoAliasing(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "local_state.json")

	var cfg config.Config

	cfg.Environment.LocalStatePath = path

	manager := local_state.NewSecurityManager(cfg)
	require.NoError(t, manager.Start())

	store := NewLocal(manager)
	ctx := t.Context()

	defaults, err := store.GetConfig(ctx)
	require.NoError(t, err)
	require.True(t, defaults.LogScrape.IsScrapeByDefault())
	require.NotEmpty(t, defaults.MetricsTemplates.DefaultURL)

	enabled := true

	saved, err := store.SaveConfig(ctx, domain.ObservabilityConfig{
		GrafanaLink: domain.ObservabilityToolLink{
			Source: domain.ToolLinkSourceExternal, ExternalURL: "https://grafana.example.com",
		},
		MetricsTemplates: domain.ObservabilityUrlTemplates{
			DefaultURL: "/d/custom?var-service={{service}}",
			TypeOverrides: map[string]string{
				domain.LabelServicePgaas: "/d/pg?var-service={{service}}",
			},
		},
		LogScrape: domain.LogScrapePolicy{
			ScrapeByDefault: &enabled,
			Allow:           []string{localSvcA},
			Deny:            []string{localSvcB},
		},
	})
	require.NoError(t, err)

	*saved.LogScrape.ScrapeByDefault = false
	saved.LogScrape.Allow[0] = localMutated
	saved.LogScrape.Deny[0] = localMutated
	saved.MetricsTemplates.TypeOverrides[localMutated] = localMutated
	saved.MetricsTemplates.DefaultURL = "/mutated"

	restarted := local_state.NewSecurityManager(cfg)
	require.NoError(t, restarted.Start())

	restartedStore := NewLocal(restarted)
	loaded, err := restartedStore.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, "https://grafana.example.com", loaded.GrafanaLink.ExternalURL)
	require.Equal(t, []string{localSvcA}, loaded.LogScrape.Allow)
	require.Equal(t, []string{localSvcB}, loaded.LogScrape.Deny)
	require.True(t, loaded.LogScrape.IsScrapeByDefault())
	require.Equal(t, "/d/custom?var-service={{service}}", loaded.MetricsTemplates.DefaultURL)
	require.NotContains(t, loaded.MetricsTemplates.TypeOverrides, localMutated)

	loaded.LogScrape.Allow[0] = "second_mutate"
	loaded.MetricsTemplates.TypeOverrides[domain.LabelServicePgaas] = "second_mutate"

	again, err := restartedStore.GetConfig(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{localSvcA}, again.LogScrape.Allow)
	require.Equal(t, "/d/pg?var-service={{service}}", again.MetricsTemplates.TypeOverrides[domain.LabelServicePgaas])

	disabled := false

	_, err = restartedStore.SaveConfig(ctx, domain.ObservabilityConfig{
		LogScrape: domain.LogScrapePolicy{ScrapeByDefault: &disabled},
	})
	require.NoError(t, err)

	afterFalse, err := restartedStore.GetConfig(ctx)
	require.NoError(t, err)
	require.False(t, afterFalse.LogScrape.IsScrapeByDefault())
	require.NotNil(t, afterFalse.LogScrape.ScrapeByDefault)
	require.False(t, *afterFalse.LogScrape.ScrapeByDefault)

	ovEnabled := true
	ov, err := restartedStore.UpsertServiceOverride(ctx, localSvcA, domain.ServiceObservabilityOverride{
		HasGrafanaOverride: true,
		GrafanaLink:        domain.ObservabilityToolLink{Source: domain.ToolLinkSourceInstance, ServiceName: "grafana_main"},
		MetricsPortEnabled: &ovEnabled,
		MetricsPort:        9187,
	})
	require.NoError(t, err)

	*ov.MetricsPortEnabled = false

	gotOv, err := restartedStore.GetServiceOverride(ctx, localSvcA)
	require.NoError(t, err)
	require.True(t, *gotOv.MetricsPortEnabled)

	gotOv.MetricsPath = localMutated
	require.Equal(t, localMutated, gotOv.MetricsPath)

	gotOvList, err := restartedStore.ListServiceOverrides(ctx)
	require.NoError(t, err)

	ovMutated := gotOvList[localSvcA]

	ovMutated.MetricsPath = "/mutated2"
	*ovMutated.MetricsPortEnabled = false
	gotOvList[localSvcA] = ovMutated

	cleanOv, err := restartedStore.GetServiceOverride(ctx, localSvcA)
	require.NoError(t, err)
	require.True(t, *cleanOv.MetricsPortEnabled)
	require.Empty(t, cleanOv.MetricsPath)

	require.NoError(t, restartedStore.DeleteServiceOverride(ctx, localSvcA))

	afterDelete, err := restartedStore.GetServiceOverride(ctx, localSvcA)
	require.NoError(t, err)
	require.Equal(t, domain.ServiceObservabilityOverride{}, afterDelete)
}
