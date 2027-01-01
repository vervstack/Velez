package observability_config

import (
	"maps"
	"slices"

	"go.vervstack.ru/Velez/internal/domain"
)

func cloneBoolPtr(in *bool) *bool {
	if in == nil {
		return nil
	}

	v := *in

	return &v
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}

	return maps.Clone(in)
}

func cloneTemplates(t domain.ObservabilityUrlTemplates) domain.ObservabilityUrlTemplates {
	return domain.ObservabilityUrlTemplates{
		DefaultURL:    t.DefaultURL,
		TypeOverrides: cloneStringMap(t.TypeOverrides),
	}
}

func cloneConfig(cfg domain.ObservabilityConfig) domain.ObservabilityConfig {
	return domain.ObservabilityConfig{
		GrafanaLink: cfg.GrafanaLink,
		MetricsLink: cfg.MetricsLink,
		TracesLink:  cfg.TracesLink,
		LogsLink:    cfg.LogsLink,
		MetricsTemplates: domain.ObservabilityUrlTemplates{
			DefaultURL:    cfg.MetricsTemplates.DefaultURL,
			TypeOverrides: cloneStringMap(cfg.MetricsTemplates.TypeOverrides),
		},
		LogsTemplates:   cloneTemplates(cfg.LogsTemplates),
		TracesTemplates: cloneTemplates(cfg.TracesTemplates),
		LogScrape: domain.LogScrapePolicy{
			ScrapeByDefault: cloneBoolPtr(cfg.LogScrape.ScrapeByDefault),
			Allow:           slices.Clone(cfg.LogScrape.Allow),
			Deny:            slices.Clone(cfg.LogScrape.Deny),
		},
	}
}

func withDefaults(cfg domain.ObservabilityConfig) domain.ObservabilityConfig {
	defaults := domain.DefaultObservabilityConfig()
	out := cloneConfig(cfg)

	if out.MetricsTemplates.DefaultURL == "" {
		out.MetricsTemplates.DefaultURL = defaults.MetricsTemplates.DefaultURL
	}

	if out.LogsTemplates.DefaultURL == "" {
		out.LogsTemplates.DefaultURL = defaults.LogsTemplates.DefaultURL
	}

	if out.TracesTemplates.DefaultURL == "" {
		out.TracesTemplates.DefaultURL = defaults.TracesTemplates.DefaultURL
	}

	if cfg.MetricsTemplates.TypeOverrides == nil {
		out.MetricsTemplates.TypeOverrides = cloneStringMap(defaults.MetricsTemplates.TypeOverrides)
	}

	if out.LogScrape.ScrapeByDefault == nil {
		out.LogScrape.ScrapeByDefault = cloneBoolPtr(defaults.LogScrape.ScrapeByDefault)
	}

	return out
}

func cloneOverride(ov domain.ServiceObservabilityOverride) domain.ServiceObservabilityOverride {
	return domain.ServiceObservabilityOverride{
		HasGrafanaOverride: ov.HasGrafanaOverride,
		GrafanaLink:        ov.GrafanaLink,
		MetricsPortEnabled: cloneBoolPtr(ov.MetricsPortEnabled),
		MetricsPort:        ov.MetricsPort,
		MetricsPath:        ov.MetricsPath,
	}
}
