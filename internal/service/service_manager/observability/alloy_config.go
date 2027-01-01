package observability

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	alloyConfigDefaultInterval = "15s"
	alloyConfigDefaultTimeout  = "10s"
	neverMatchRegex            = "a^"
	dockerSocketPath           = "unix:///var/run/docker.sock"
	relabelActionReplace       = "replace"
	relabelActionDrop          = "drop"
	relabelActionKeep          = "keep"
	regexNonEmpty              = "(.+)"
	regexAny                   = "(.*)"
	tmpLabelService            = "__tmp_service"
	tmpLabelContainer          = "__tmp_container"
	labelServiceKey            = "service"
	internalAddressLabel       = "__address__"
	internalMetricsPathLabel   = "__metrics_path__"
	dockerLabelPrefix          = "__meta_docker_container_label_"
	logDropOlderThan           = "24h"
)

type AlloyScrapeTarget struct {
	Address string
	Path    string
	Service string
}

type AlloyRenderInput struct {
	Config              domain.ObservabilityConfig
	LokiPushURL         string
	VictoriaMetricsURL  string
	TempoOTLPEndpoint   string
	CadvisorTarget      string
	ExtraMetricsTargets []AlloyScrapeTarget
	ScrapeInterval      string
	ScrapeTimeout       string
}

type AlloyRelabelRule struct {
	SourceLabels []string
	Separator    string
	TargetLabel  string
	Regex        string
	Replacement  string
	Action       string
}

// RenderAlloyConfig renders deterministic Grafana Alloy River config for the given resolved endpoints.
func RenderAlloyConfig(in AlloyRenderInput) string {
	var b strings.Builder

	b.WriteString("logging {\n  level = \"warn\"\n}\n\n")

	lokiURL := lokiPushURL(in.LokiPushURL)
	if lokiURL != "" {
		renderLogsPipeline(&b, in.Config.LogScrape, lokiURL)
	}

	vmURL := vmWriteURL(in.VictoriaMetricsURL)
	if vmURL != "" {
		interval, timeout := scrapeTiming(in)
		renderMetricsPipeline(&b, vmURL, interval, timeout, in.CadvisorTarget, in.ExtraMetricsTargets)
	}

	tempoTarget := ""

	if in.TempoOTLPEndpoint != "" {
		normalized, err := tempoOtlpTargetFromURL(in.TempoOTLPEndpoint)
		if err == nil {
			tempoTarget = normalized
		}
	}

	if tempoTarget != "" {
		renderTracesPipeline(&b, tempoTarget)
	}

	return b.String()
}

// BuildLogScrapeRules builds relabel rules implementing Deny > Allow > ScrapeByDefault.
func BuildLogScrapeRules(policy domain.LogScrapePolicy) []AlloyRelabelRule {
	rules := []AlloyRelabelRule{
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.VervServiceLabel)},
			Regex:        regexNonEmpty,
			TargetLabel:  tmpLabelService,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{"__meta_docker_container_name"},
			Regex:        "^/(.*)$",
			TargetLabel:  tmpLabelContainer,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{tmpLabelContainer},
			Regex:        regexNonEmpty,
			TargetLabel:  labelServiceKey,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{tmpLabelService},
			Regex:        regexNonEmpty,
			TargetLabel:  labelServiceKey,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{tmpLabelContainer},
			Regex:        regexNonEmpty,
			TargetLabel:  "container",
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.AlloyCollectorLabel)},
			Regex:        regexNonEmpty,
			Action:       relabelActionDrop,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(cadvisorLabel)},
			Regex:        regexNonEmpty,
			Action:       relabelActionDrop,
		},
	}

	deny := cleanStringList(policy.Deny)
	if len(deny) > 0 {
		rules = append(rules, AlloyRelabelRule{
			SourceLabels: []string{tmpLabelService, tmpLabelContainer},
			Separator:    ";",
			Regex:        exactListMatchRegex(deny),
			Action:       relabelActionDrop,
		})
	}

	if !policy.IsScrapeByDefault() {
		allowRegex := neverMatchRegex
		if allow := cleanStringList(policy.Allow); len(allow) > 0 {
			allowRegex = exactListMatchRegex(allow)
		}

		rules = append(rules, AlloyRelabelRule{
			SourceLabels: []string{tmpLabelService, tmpLabelContainer},
			Separator:    ";",
			Regex:        allowRegex,
			Action:       relabelActionKeep,
		})
	}

	return rules
}

func renderLogsPipeline(b *strings.Builder, policy domain.LogScrapePolicy, lokiURL string) {
	b.WriteString("discovery.docker \"logs\" {\n  host = " + strconv.Quote(dockerSocketPath) + "\n}\n\n")
	b.WriteString("discovery.relabel \"logs\" {\n  targets = discovery.docker.logs.targets\n\n")

	for _, rule := range BuildLogScrapeRules(policy) {
		writeRelabelRule(b, rule)
	}

	b.WriteString("}\n\n")
	b.WriteString("loki.source.docker \"default\" {\n")
	b.WriteString("  host = " + strconv.Quote(dockerSocketPath) + "\n")
	b.WriteString("  targets = discovery.relabel.logs.output\n")
	b.WriteString("  forward_to = [loki.process.default.receiver]\n")
	b.WriteString("}\n\n")
	b.WriteString("loki.process \"default\" {\n")
	b.WriteString("  stage.drop {\n    older_than = " + strconv.Quote(logDropOlderThan) + "\n  }\n")
	b.WriteString("  forward_to = [loki.write.default.receiver]\n")
	b.WriteString("}\n\n")
	b.WriteString("loki.write \"default\" {\n  endpoint {\n    url = " + strconv.Quote(lokiURL) + "\n  }\n}\n\n")
}

func renderMetricsPipeline(
	b *strings.Builder, vmURL, interval, timeout, cadvisorTarget string, extraTargets []AlloyScrapeTarget,
) {
	b.WriteString("prometheus.remote_write \"vm\" {\n  endpoint {\n    url = " + strconv.Quote(vmURL) + "\n  }\n}\n\n")
	b.WriteString("discovery.docker \"metrics\" {\n  host = " + strconv.Quote(dockerSocketPath) + "\n}\n\n")
	b.WriteString("discovery.relabel \"metrics\" {\n  targets = discovery.docker.metrics.targets\n\n")

	for _, rule := range metricsRelabelRules() {
		writeRelabelRule(b, rule)
	}

	b.WriteString("}\n\n")
	writePrometheusScrape(
		b, "service_metrics", "discovery.relabel.metrics.output", interval, timeout, vmReceiver(),
	)

	if len(extraTargets) > 0 {
		writeExtraMetricsScrape(b, extraTargets, interval, timeout)
	}

	if cadvisorTarget != "" {
		writeCadvisorScrape(b, cadvisorTarget, interval, timeout)
	}
}

func metricsRelabelRules() []AlloyRelabelRule {
	return []AlloyRelabelRule{
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.AlloyCollectorLabel)},
			Regex:        regexNonEmpty,
			Action:       relabelActionDrop,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(cadvisorLabel)},
			Regex:        regexNonEmpty,
			Action:       relabelActionDrop,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.MetricsPortLabel)},
			Regex:        regexNonEmpty,
			Action:       relabelActionKeep,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.MetricsPortLabel)},
			TargetLabel:  "__tmp_metrics_port",
			Regex:        regexNonEmpty,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{internalAddressLabel, "__tmp_metrics_port"},
			Separator:    ",",
			TargetLabel:  internalAddressLabel,
			Regex:        "^(.+):[0-9]+,([0-9]+)$",
			Replacement:  "${1}:${2}",
			Action:       relabelActionReplace,
		},
		{
			TargetLabel: internalMetricsPathLabel,
			Regex:       regexAny,
			Replacement: defaultMetricsPath,
			Action:      relabelActionReplace,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.MetricsPathLabel)},
			TargetLabel:  internalMetricsPathLabel,
			Regex:        regexNonEmpty,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(labels.VervServiceLabel)},
			TargetLabel:  labelServiceKey,
			Regex:        regexNonEmpty,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
		{
			SourceLabels: []string{dockerLabelPrefix + labelSuffix(exporterForLabel)},
			TargetLabel:  labelServiceKey,
			Regex:        regexNonEmpty,
			Replacement:  "$1",
			Action:       relabelActionReplace,
		},
	}
}

func writePrometheusScrape(
	b *strings.Builder, name, targetsExpr, interval, timeout, receiverExpr string,
) {
	b.WriteString("prometheus.scrape \"" + name + "\" {\n")
	b.WriteString("  targets = " + targetsExpr + "\n")
	b.WriteString("  forward_to = [" + receiverExpr + "]\n")
	b.WriteString("  scrape_interval = " + strconv.Quote(interval) + "\n")
	b.WriteString("  scrape_timeout = " + strconv.Quote(timeout) + "\n")
	b.WriteString("}\n\n")
}

func writeExtraMetricsScrape(b *strings.Builder, extra []AlloyScrapeTarget, interval, timeout string) {
	ordered := slices.Clone(extra)
	slices.SortFunc(ordered, func(a, b AlloyScrapeTarget) int {
		return strings.Compare(a.Service+"\x00"+a.Address, b.Service+"\x00"+b.Address)
	})

	lines := make([]string, 0, len(ordered))
	seen := make(map[string]struct{}, len(ordered))

	for _, t := range ordered {
		if t.Address == "" {
			continue
		}

		path := t.Path
		if path == "" {
			path = defaultMetricsPath
		}

		m := map[string]string{
			internalAddressLabel:     t.Address,
			internalMetricsPathLabel: path,
			"instance":               t.Address,
		}
		if t.Service != "" {
			m[labelServiceKey] = t.Service
		}

		line := renderRiverMap(m)
		if _, dup := seen[line]; !dup {
			seen[line] = struct{}{}
			lines = append(lines, line)
		}
	}

	if len(lines) == 0 {
		return
	}

	slices.Sort(lines)
	b.WriteString("prometheus.scrape \"override_metrics\" {\n  targets = [\n")

	for _, line := range lines {
		b.WriteString("    " + line + ",\n")
	}

	b.WriteString("  ]\n")
	b.WriteString("  forward_to = [" + vmReceiver() + "]\n")
	b.WriteString("  scrape_interval = " + strconv.Quote(interval) + "\n")
	b.WriteString("  scrape_timeout = " + strconv.Quote(timeout) + "\n")
	b.WriteString("}\n\n")
}

func writeCadvisorScrape(b *strings.Builder, cadvisorTarget, interval, timeout string) {
	m := map[string]string{
		internalAddressLabel: cadvisorTarget,
		"job":                "cadvisor",
	}
	targetsExpr := "[" + renderRiverMap(m) + "]"

	writePrometheusScrape(
		b, "cadvisor", targetsExpr, interval, timeout, "prometheus.relabel.cadvisor_metrics.receiver",
	)

	b.WriteString("prometheus.relabel \"cadvisor_metrics\" {\n")
	b.WriteString("  forward_to = [" + vmReceiver() + "]\n\n")
	b.WriteString("  rule {\n")
	b.WriteString("    source_labels = [\"container_label_VERV_SERVICE\"]\n")
	b.WriteString("    regex = \"(.+)\"\n")
	b.WriteString("    target_label = \"service\"\n    replacement = \"$1\"\n  }\n\n")
	b.WriteString("  rule {\n    action = \"labeldrop\"\n    regex = \"container_label_.*\"\n  }\n")
	b.WriteString("}\n\n")
}

func renderTracesPipeline(b *strings.Builder, tempoTarget string) {
	grpcAddr := "0.0.0.0:" + strconv.Itoa(domain.AlloyOtlpGrpcPort)
	httpAddr := "0.0.0.0:" + strconv.Itoa(domain.AlloyOtlpHttpPort)

	b.WriteString("otelcol.receiver.otlp \"default\" {\n")
	b.WriteString("  grpc {\n    endpoint = " + strconv.Quote(grpcAddr) + "\n  }\n")
	b.WriteString("  http {\n    endpoint = " + strconv.Quote(httpAddr) + "\n  }\n")
	b.WriteString("  output {\n    traces = [otelcol.exporter.otlp.tempo.input]\n  }\n}\n\n")
	b.WriteString("otelcol.exporter.otlp \"tempo\" {\n")
	b.WriteString("  client {\n    endpoint = " + strconv.Quote(tempoTarget) + "\n")
	b.WriteString("    tls {\n      insecure = true\n      insecure_skip_verify = true\n    }\n")
	b.WriteString("  }\n}\n\n")
}

func writeRelabelRule(b *strings.Builder, rule AlloyRelabelRule) {
	b.WriteString("  rule {\n")

	if len(rule.SourceLabels) > 0 {
		quoted := make([]string, 0, len(rule.SourceLabels))
		for _, l := range rule.SourceLabels {
			quoted = append(quoted, strconv.Quote(l))
		}

		b.WriteString("    source_labels = [" + strings.Join(quoted, ", ") + "]\n")
	}

	if rule.Separator != "" {
		b.WriteString("    separator = " + strconv.Quote(rule.Separator) + "\n")
	}

	if rule.TargetLabel != "" {
		b.WriteString("    target_label = " + strconv.Quote(rule.TargetLabel) + "\n")
	}

	if rule.Regex != "" {
		b.WriteString("    regex = " + strconv.Quote(rule.Regex) + "\n")
	}

	if rule.Replacement != "" {
		b.WriteString("    replacement = " + strconv.Quote(rule.Replacement) + "\n")
	}

	action := rule.Action
	if action == "" {
		action = relabelActionReplace
	}

	b.WriteString("    action = " + strconv.Quote(action) + "\n")
	b.WriteString("  }\n\n")
}

func exactListMatchRegex(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		if item != "" {
			quoted = append(quoted, regexp.QuoteMeta(item))
		}
	}

	if len(quoted) == 0 {
		return neverMatchRegex
	}

	alt := strings.Join(quoted, "|")

	return "(?:(?:" + alt + ")(?:;[^;]*)?|[^;]*;(?:" + alt + "))"
}

func simulateRelabelRules(rules []AlloyRelabelRule, inputLabels map[string]string) (map[string]string, bool) {
	labelsMap := maps.Clone(inputLabels)
	if labelsMap == nil {
		labelsMap = map[string]string{}
	}

	for _, rule := range rules {
		action := rule.Action
		if action == "" {
			action = relabelActionReplace
		}

		sep := rule.Separator
		if sep == "" {
			sep = ";"
		}

		re := rule.Regex
		if re == "" {
			re = regexAny
		}

		matched := compileAnchoredRelabelRegex(re)

		switch action {
		case relabelActionDrop:
			val := joinSourceLabels(labelsMap, rule.SourceLabels, sep)
			if matched.MatchString(val) {
				return nil, false
			}
		case relabelActionKeep:
			val := joinSourceLabels(labelsMap, rule.SourceLabels, sep)
			if !matched.MatchString(val) {
				return nil, false
			}
		default:
			val := joinSourceLabels(labelsMap, rule.SourceLabels, sep)
			idx := matched.FindStringSubmatchIndex(val)

			if idx != nil {
				out := matched.ExpandString([]byte(nil), rule.Replacement, val, idx)
				if rule.TargetLabel != "" {
					labelsMap[rule.TargetLabel] = string(out)
				}
			}
		}
	}

	return labelsMap, true
}

func compileAnchoredRelabelRegex(pattern string) *regexp.Regexp {
	return regexp.MustCompile("^(?:" + pattern + ")$")
}

func joinSourceLabels(labelsMap map[string]string, keys []string, sep string) string {
	vals := make([]string, 0, len(keys))
	for _, k := range keys {
		vals = append(vals, labelsMap[k])
	}

	return strings.Join(vals, sep)
}

func renderRiverMap(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	parts := make([]string, 0, len(keys))

	for _, k := range keys {
		parts = append(parts, strconv.Quote(k)+" = "+strconv.Quote(m[k]))
	}

	return "{ " + strings.Join(parts, ", ") + " }"
}

func scrapeTiming(in AlloyRenderInput) (string, string) {
	interval := in.ScrapeInterval
	if interval == "" {
		interval = alloyConfigDefaultInterval
	}

	timeout := in.ScrapeTimeout
	if timeout == "" {
		if interval == alloyConfigDefaultInterval {
			timeout = alloyConfigDefaultTimeout
		} else {
			timeout = interval
		}
	}

	return interval, timeout
}

func vmReceiver() string {
	return "prometheus.remote_write.vm.receiver"
}

func labelSuffix(label string) string {
	return strings.ReplaceAll(label, ".", "_")
}
