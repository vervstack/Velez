package observability

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// ResolveTemplateURL substitutes placeholders and resolves a relative path against baseBrowserURL.
func ResolveTemplateURL(baseBrowserURL, tmpl, serviceName, serviceTypeLabel, containerName string) string {
	return resolveTemplateURL(baseBrowserURL, tmpl, serviceName, serviceTypeLabel, containerName)
}

func resolveTemplateURL(baseBrowserURL, tmpl, serviceName, serviceTypeLabel, containerName string) string {
	trimmed := strings.TrimSpace(tmpl)
	if trimmed == "" {
		return ""
	}

	substituted := strings.NewReplacer(
		"{{service}}", url.QueryEscape(serviceName),
		"{{service_type}}", url.QueryEscape(serviceTypeLabel),
		"{{container}}", url.QueryEscape(containerName),
	).Replace(trimmed)

	if strings.HasPrefix(substituted, "/") {
		base := strings.TrimRight(strings.TrimSpace(baseBrowserURL), "/")
		if base == "" {
			return ""
		}

		return base + substituted
	}

	if strings.HasPrefix(substituted, "http://") || strings.HasPrefix(substituted, "https://") {
		return substituted
	}

	return ""
}

func selectSignalTemplate(t domain.ObservabilityUrlTemplates, fallback string, typeLabels []string) string {
	for _, label := range typeLabels {
		if tmpl := t.TypeOverrides[label]; tmpl != "" {
			return tmpl
		}
	}

	if t.DefaultURL != "" {
		return t.DefaultURL
	}

	return fallback
}

func lokiPushURL(base string) string {
	return endpointWithSuffix(base, "/loki/api/v1/push")
}

func vmWriteURL(base string) string {
	return endpointWithSuffix(base, "/api/v1/write")
}

func endpointWithSuffix(base, suffix string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(base), "/")
	if trimmed == "" {
		return ""
	}

	if strings.HasSuffix(trimmed, suffix) {
		return trimmed
	}

	return trimmed + suffix
}

func tempoOtlpTargetFromURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "empty traces URL")
	}

	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		u, err = url.Parse(httpSchemePrefix + trimmed)
		if err != nil {
			return "", rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "invalid traces URL "+raw)
		}
	}

	hostname := u.Hostname()
	if hostname == "" {
		return "", rerrors.Wrap(user_errors.ErrObservabilityInvalidLink, "missing host in traces URL "+raw)
	}

	port := u.Port()
	if port == "" {
		port = strconv.Itoa(domain.TempoOtlpGrpcPort)
	}

	return net.JoinHostPort(hostname, port), nil
}

func serviceTypeLabelOf(labelsList []string) string {
	if len(labelsList) > 0 {
		return labelsList[0]
	}

	return ""
}
