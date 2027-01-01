package labels

const (
	// GrafanaInstanceLabel marks a Grafana AAS container (value: instance service name).
	GrafanaInstanceLabel = "velez.grafana"
	// LokiInstanceLabel marks a Loki AAS container (value: instance service name).
	LokiInstanceLabel = "velez.loki"
	// VictoriaMetricsInstanceLabel marks a VictoriaMetrics AAS container.
	VictoriaMetricsInstanceLabel = "velez.victoriametrics"
	// TempoInstanceLabel marks a Tempo AAS container.
	TempoInstanceLabel = "velez.tempo"

	// AlloyCollectorLabel marks a Velez-managed Alloy collector container.
	// Only containers with this label (non-empty value) have their config
	// rewritten by the Observability plugin — external Promtail/Alloy are never touched.
	AlloyCollectorLabel = "velez.observability.alloy"

	// MetricsPortLabel on a container tells Velez-managed Alloy which container
	// port serves Prometheus metrics (value: port number as string).
	MetricsPortLabel = "velez.metrics.port"
	// MetricsPathLabel optionally overrides the default /metrics scrape path.
	MetricsPathLabel = "velez.metrics.path"
	// OtelPortLabel mirrors app.otel_port from .verv deployment.yaml (value: port).
	OtelPortLabel = "velez.otel.port"

	// PluginLabel marks containers deployed for a Velez plugin (value: plugin name).
	PluginLabel = "velez.plugin"

	GrafanaNamePrefix         = "grafana_"
	LokiNamePrefix            = "loki_"
	VictoriaMetricsNamePrefix = "victoriametrics_"
	TempoNamePrefix           = "tempo_"

	PostgresExporterLabel = "velez.postgres.exporter"
)
