package domain

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	ObservabilityEngineGrafana         = "grafana"
	ObservabilityEngineLoki            = "loki"
	ObservabilityEngineVictoriaMetrics = "victoriametrics"
	ObservabilityEngineTempo           = "tempo"
	ObservabilityEngineAlloy           = "alloy"

	GrafanaDefaultPort         = 3000
	LokiDefaultPort            = 3100
	VictoriaMetricsDefaultPort = 8428
	TempoDefaultPort           = 3200
	TempoOtlpGrpcPort          = 4317
	TempoOtlpHttpPort          = 4318
	PostgresExporterPort       = 9187
	AlloyHttpPort              = 12345
	AlloyOtlpGrpcPort          = 4317
	AlloyOtlpHttpPort          = 4318

	GrafanaAdminUserEnv       = "GF_SECURITY_ADMIN_USER"
	GrafanaAdminPasswordEnv   = "GF_SECURITY_ADMIN_PASSWORD"
	GrafanaDefaultAdminUser   = "admin"
	SecretScopeGrafana        = "grafana"
	SecretKeyGrafanaPassword  = "admin_password"
	GrafanaDashboardServiceID = "velez-service-overview"
	GrafanaDashboardPgID      = "velez-postgres"

	ToolLinkSourceInstance = "instance"
	ToolLinkSourceExternal = "external"

	ObservabilityPluginName = "grafana"
)

// ObservabilityToolLink points at a Grafana or backend target.
type ObservabilityToolLink struct {
	Source      string `json:"source,omitempty"`
	ServiceName string `json:"service_name,omitempty"`
	ExternalURL string `json:"external_url,omitempty"`
	BrowserURL  string `json:"browser_url,omitempty"`
}

// LogScrapePolicy controls log scraping of Velez-managed Alloy only.
// Precedence: Deny > Allow > ScrapeByDefault.
type LogScrapePolicy struct {
	ScrapeByDefault *bool    `json:"scrape_by_default,omitempty"`
	Allow           []string `json:"allow,omitempty"`
	Deny            []string `json:"deny,omitempty"`
}

type ObservabilityUrlTemplates struct {
	DefaultURL    string            `json:"default_url,omitempty"`
	TypeOverrides map[string]string `json:"type_overrides,omitempty"`
}

type ObservabilityConfig struct {
	GrafanaLink      ObservabilityToolLink     `json:"grafana_link"`
	MetricsLink      ObservabilityToolLink     `json:"metrics_link"`
	TracesLink       ObservabilityToolLink     `json:"traces_link"`
	LogsLink         ObservabilityToolLink     `json:"logs_link"`
	MetricsTemplates ObservabilityUrlTemplates `json:"metrics_templates"`
	LogsTemplates    ObservabilityUrlTemplates `json:"logs_templates"`
	TracesTemplates  ObservabilityUrlTemplates `json:"traces_templates"`
	LogScrape        LogScrapePolicy           `json:"log_scrape"`
}

// ServiceObservabilityOverrides maps a Verv service name to its observability overrides.
type ServiceObservabilityOverrides map[string]ServiceObservabilityOverride

// ServiceObservabilityOverride stores per-service overrides of global defaults.
type ServiceObservabilityOverride struct {
	HasGrafanaOverride bool                  `json:"has_grafana_override,omitempty"`
	GrafanaLink        ObservabilityToolLink `json:"grafana_link"`
	MetricsPortEnabled *bool                 `json:"metrics_port_enabled,omitempty"`
	MetricsPort        uint32                `json:"metrics_port,omitempty"`
	MetricsPath        string                `json:"metrics_path,omitempty"`
}

func (p LogScrapePolicy) IsScrapeByDefault() bool {
	return p.ScrapeByDefault == nil || *p.ScrapeByDefault
}

// ShouldScrape evaluates the single canonical log scrape predicate.
func (p LogScrapePolicy) ShouldScrape(serviceName, containerName string) bool {
	for _, denied := range p.Deny {
		if denied != "" && (denied == serviceName || denied == containerName) {
			return false
		}
	}

	for _, allowed := range p.Allow {
		if allowed != "" && (allowed == serviceName || allowed == containerName) {
			return true
		}
	}

	return p.IsScrapeByDefault()
}

// ScrapeRuleSummary returns a short human-readable rule description for tooltips.
func (p LogScrapePolicy) ScrapeRuleSummary(serviceName, containerName string) string {
	for _, denied := range p.Deny {
		if denied != "" && (denied == serviceName || denied == containerName) {
			return "denylist"
		}
	}

	for _, allowed := range p.Allow {
		if allowed != "" && (allowed == serviceName || allowed == containerName) {
			return "allowlist"
		}
	}

	if p.IsScrapeByDefault() {
		return "default: scrape all"
	}

	return "default: ignore new containers"
}

// WithServiceLogScrape returns a new policy with serviceName explicitly enabled
// or disabled without mutating the input slices.
func WithServiceLogScrape(policy LogScrapePolicy, serviceName string, enabled bool) LogScrapePolicy {
	copied := LogScrapePolicy{
		ScrapeByDefault: policy.ScrapeByDefault,
		Allow:           slices.Clone(policy.Allow),
		Deny:            slices.Clone(policy.Deny),
	}

	copied.Allow = slices.DeleteFunc(copied.Allow, func(s string) bool { return s == serviceName })
	copied.Deny = slices.DeleteFunc(copied.Deny, func(s string) bool { return s == serviceName })

	if enabled {
		if !copied.IsScrapeByDefault() {
			copied.Allow = append(copied.Allow, serviceName)
		}

		return copied
	}

	if copied.IsScrapeByDefault() {
		copied.Deny = append(copied.Deny, serviceName)
	}

	return copied
}

func GrafanaBareName(name string) (string, error) {
	return observabilityBareName(labels.GrafanaNamePrefix, name)
}

func GrafanaServiceName(name string) (string, error) {
	return observabilityServiceName(labels.GrafanaNamePrefix, name)
}

func LokiBareName(name string) (string, error) {
	return observabilityBareName(labels.LokiNamePrefix, name)
}

func LokiServiceName(name string) (string, error) {
	return observabilityServiceName(labels.LokiNamePrefix, name)
}

func VictoriaMetricsBareName(name string) (string, error) {
	return observabilityBareName(labels.VictoriaMetricsNamePrefix, name)
}

func VictoriaMetricsServiceName(name string) (string, error) {
	return observabilityServiceName(labels.VictoriaMetricsNamePrefix, name)
}

func TempoBareName(name string) (string, error) {
	return observabilityBareName(labels.TempoNamePrefix, name)
}

func TempoServiceName(name string) (string, error) {
	return observabilityServiceName(labels.TempoNamePrefix, name)
}

func GrafanaAdminPasswordSecretRef(owner string) SecretRef {
	return SecretRef{Scope: SecretScopeGrafana, Owner: owner, Key: SecretKeyGrafanaPassword}
}

// DefaultObservabilityConfig returns plugin defaults matching product rules.
func DefaultObservabilityConfig() ObservabilityConfig {
	defaultScrape := true

	return ObservabilityConfig{
		MetricsTemplates: ObservabilityUrlTemplates{
			DefaultURL: "/d/" + GrafanaDashboardServiceID + "/" + GrafanaDashboardServiceID + "?var-service={{service}}",
			TypeOverrides: map[string]string{
				LabelServicePgaas: "/d/" + GrafanaDashboardPgID + "/" + GrafanaDashboardPgID + "?var-service={{service}}",
			},
		},
		LogsTemplates: ObservabilityUrlTemplates{
			DefaultURL: BuildLokiExploreURLTemplate("loki"),
		},
		TracesTemplates: ObservabilityUrlTemplates{
			DefaultURL: BuildTempoTraceQLURLTemplate("tempo"),
		},
		LogScrape: LogScrapePolicy{
			ScrapeByDefault: &defaultScrape,
		},
	}
}

// BuildLokiExploreURLTemplate builds a deterministic Grafana Explore URL template
// for Loki logs filtered by service label and containing a literal {{service}} token.
func BuildLokiExploreURLTemplate(lokiUID string) string {
	return buildExploreURLTemplate(lokiUID, "logs", `{service="{{service}}"}`)
}

// BuildTempoTraceQLURLTemplate builds an Explore TraceQL URL template for Tempo.
func BuildTempoTraceQLURLTemplate(tempoUID string) string {
	return buildExploreURLTemplate(tempoUID, "traceql", `{ resource.service.name = "{{service}}" }`)
}

func observabilityBareName(prefix, name string) (string, error) {
	bare := strings.TrimPrefix(strings.TrimSpace(name), prefix)

	err := ValidateInstanceName(bare)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return bare, nil
}

func observabilityServiceName(prefix, name string) (string, error) {
	bare, err := observabilityBareName(prefix, name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return prefix + bare, nil
}

func buildExploreURLTemplate(datasourceUID, queryType, exprTemplate string) string {
	marker := "VERVSERVICETOKEN"

	exprField := "expr"
	dsType := "loki"

	if queryType == "traceql" {
		exprField = "query"
		dsType = "tempo"
	}

	left := map[string]any{
		"datasource": datasourceUID,
		"queries": []map[string]any{
			{
				"refId":      "A",
				"datasource": map[string]string{"type": dsType, "uid": datasourceUID},
				exprField:    strings.ReplaceAll(exprTemplate, "{{service}}", marker),
				"queryType":  queryType,
			},
		},
		"range": map[string]string{"from": "now-1h", "to": "now"},
	}

	raw, err := json.Marshal(left)
	if err != nil {
		return ""
	}

	escaped := url.Values{"left": {string(raw)}}.Encode()

	return "/explore?" + strings.ReplaceAll(escaped, marker, "{{service}}")
}
