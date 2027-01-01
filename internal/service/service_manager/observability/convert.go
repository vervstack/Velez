package observability

import (
	"maps"
	"net/url"
	"slices"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func toolLinkToProto(link domain.ObservabilityToolLink) *velez_api.ObservabilityToolLink {
	return &velez_api.ObservabilityToolLink{
		Source:      link.Source,
		ServiceName: link.ServiceName,
		ExternalUrl: link.ExternalURL,
		BrowserUrl:  link.BrowserURL,
	}
}

func toolLinkFromProto(link *velez_api.ObservabilityToolLink) domain.ObservabilityToolLink {
	return domain.ObservabilityToolLink{
		Source:      strings.TrimSpace(link.GetSource()),
		ServiceName: strings.TrimSpace(link.GetServiceName()),
		ExternalURL: strings.TrimSpace(link.GetExternalUrl()),
		BrowserURL:  strings.TrimSpace(link.GetBrowserUrl()),
	}
}

func templatesToProto(t domain.ObservabilityUrlTemplates) *velez_api.ObservabilityUrlTemplates {
	out := make(map[string]string, len(t.TypeOverrides))
	maps.Copy(out, t.TypeOverrides)

	return &velez_api.ObservabilityUrlTemplates{
		DefaultUrl:    t.DefaultURL,
		TypeOverrides: out,
	}
}

func templatesFromProto(t *velez_api.ObservabilityUrlTemplates) domain.ObservabilityUrlTemplates {
	out := make(map[string]string, len(t.GetTypeOverrides()))
	maps.Copy(out, t.GetTypeOverrides())

	return domain.ObservabilityUrlTemplates{
		DefaultURL:    t.GetDefaultUrl(),
		TypeOverrides: out,
	}
}

func scrapePolicyToProto(p domain.LogScrapePolicy) *velez_api.LogScrapePolicy {
	return &velez_api.LogScrapePolicy{
		ScrapeByDefault: copyBoolPtr(p.ScrapeByDefault),
		Allow:           slices.Clone(p.Allow),
		Deny:            slices.Clone(p.Deny),
	}
}

func scrapePolicyFromProto(p *velez_api.LogScrapePolicy) domain.LogScrapePolicy {
	out := domain.LogScrapePolicy{
		Allow: slices.Clone(p.GetAllow()),
		Deny:  slices.Clone(p.GetDeny()),
	}

	if p != nil && p.ScrapeByDefault != nil {
		out.ScrapeByDefault = copyBoolPtr(p.ScrapeByDefault)
	}

	return out
}

func configToProto(cfg domain.ObservabilityConfig) *velez_api.ObservabilityConfig {
	return &velez_api.ObservabilityConfig{
		GrafanaLink:      toolLinkToProto(cfg.GrafanaLink),
		MetricsLink:      toolLinkToProto(cfg.MetricsLink),
		TracesLink:       toolLinkToProto(cfg.TracesLink),
		LogsLink:         toolLinkToProto(cfg.LogsLink),
		MetricsTemplates: templatesToProto(cfg.MetricsTemplates),
		LogsTemplates:    templatesToProto(cfg.LogsTemplates),
		TracesTemplates:  templatesToProto(cfg.TracesTemplates),
		LogScrape:        scrapePolicyToProto(cfg.LogScrape),
	}
}

func configFromProto(cfg *velez_api.ObservabilityConfig) domain.ObservabilityConfig {
	return domain.ObservabilityConfig{
		GrafanaLink:      toolLinkFromProto(cfg.GetGrafanaLink()),
		MetricsLink:      toolLinkFromProto(cfg.GetMetricsLink()),
		TracesLink:       toolLinkFromProto(cfg.GetTracesLink()),
		LogsLink:         toolLinkFromProto(cfg.GetLogsLink()),
		MetricsTemplates: templatesFromProto(cfg.GetMetricsTemplates()),
		LogsTemplates:    templatesFromProto(cfg.GetLogsTemplates()),
		TracesTemplates:  templatesFromProto(cfg.GetTracesTemplates()),
		LogScrape:        scrapePolicyFromProto(cfg.GetLogScrape()),
	}
}

func copyBoolPtr(in *bool) *bool {
	if in == nil {
		return nil
	}

	v := *in

	return &v
}

func validateToolLink(link domain.ObservabilityToolLink) error {
	switch link.Source {
	case "":
		return nil
	case domain.ToolLinkSourceInstance:
		if link.ServiceName == "" {
			return rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "service_name is required for instance link")
		}

		return nil
	case domain.ToolLinkSourceExternal:
		err := validateHTTPURL(link.ExternalURL)
		if err != nil {
			return rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, err.Error())
		}

		if link.BrowserURL != "" {
			err := validateHTTPURL(link.BrowserURL)
			if err != nil {
				return rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "invalid browser_url: "+err.Error())
			}
		}

		return nil
	default:
		return rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "unknown link source "+link.Source)
	}
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != schemeHTTP && u.Scheme != schemeHTTPS) {
		return rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "url must start with http:// or https://: "+raw)
	}

	return nil
}

func validateURLTemplates(t domain.ObservabilityUrlTemplates) error {
	err := validateTemplateString(t.DefaultURL)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for label, tmpl := range t.TypeOverrides {
		err := validateTemplateString(tmpl)
		if err != nil {
			return rerrors.Wrap(err, "override "+label)
		}
	}

	return nil
}

func validateTemplateString(tmpl string) error {
	trimmed := strings.TrimSpace(tmpl)
	if trimmed == "" {
		return nil
	}

	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, httpSchemePrefix) ||
		strings.HasPrefix(trimmed, "https://") {
		return nil
	}

	return rerrors.Wrap(user_errors.ErrObservabilityInvalidTemplate, trimmed)
}

func normalizeConfigForSave(cfg domain.ObservabilityConfig) (domain.ObservabilityConfig, error) {
	links := []domain.ObservabilityToolLink{cfg.GrafanaLink, cfg.MetricsLink, cfg.TracesLink, cfg.LogsLink}
	for _, link := range links {
		err := validateToolLink(link)
		if err != nil {
			return domain.ObservabilityConfig{}, rerrors.Wrap(err)
		}
	}

	templates := []domain.ObservabilityUrlTemplates{cfg.MetricsTemplates, cfg.LogsTemplates, cfg.TracesTemplates}
	for _, t := range templates {
		err := validateURLTemplates(t)
		if err != nil {
			return domain.ObservabilityConfig{}, rerrors.Wrap(err)
		}
	}

	out := cfg

	out.LogScrape = normalizeScrapePolicy(cfg.LogScrape)
	out.MetricsTemplates = normalizeTemplates(cfg.MetricsTemplates)
	out.LogsTemplates = normalizeTemplates(cfg.LogsTemplates)
	out.TracesTemplates = normalizeTemplates(cfg.TracesTemplates)

	return out, nil
}

func normalizeTemplates(t domain.ObservabilityUrlTemplates) domain.ObservabilityUrlTemplates {
	out := make(map[string]string, len(t.TypeOverrides))
	for k, v := range t.TypeOverrides {
		key := strings.TrimSpace(k)
		if key != "" {
			out[key] = v
		}
	}

	return domain.ObservabilityUrlTemplates{DefaultURL: t.DefaultURL, TypeOverrides: out}
}

func normalizeScrapePolicy(p domain.LogScrapePolicy) domain.LogScrapePolicy {
	allow := cleanStringList(p.Allow)
	deny := cleanStringList(p.Deny)
	denySet := make(map[string]struct{}, len(deny))

	for _, d := range deny {
		denySet[d] = struct{}{}
	}

	allow = slices.DeleteFunc(allow, func(item string) bool {
		_, denied := denySet[item]

		return denied
	})

	return domain.LogScrapePolicy{
		ScrapeByDefault: copyBoolPtr(p.ScrapeByDefault),
		Allow:           allow,
		Deny:            deny,
	}
}

func cleanStringList(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))

	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}

		if _, ok := seen[trimmed]; ok {
			continue
		}

		seen[trimmed] = struct{}{}

		out = append(out, trimmed)
	}

	return out
}
