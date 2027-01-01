package observability

const (
	// ExporterForLabel stores the exact PG AAS service name an exporter belongs to.
	ExporterForLabel = "velez.postgres.exporter.for"
	// CadvisorLabel marks Velez-managed cAdvisor helper containers.
	CadvisorLabel = "velez.observability.cadvisor"

	cadvisorLabel          = CadvisorLabel
	exporterForLabel       = ExporterForLabel
	alloyDefaultImage      = "grafana/alloy:v1.10.2"
	cadvisorImage          = "gcr.io/cadvisor/cadvisor:v0.52.1"
	pgExporterImage        = "prometheuscommunity/postgres-exporter:v0.16.0"
	alloyContainerBaseName = "velez_observability_alloy"
	alloyConfigFilePath    = "/etc/alloy/config.alloy"
	alloyConfigDir         = "/etc/alloy"
	alloyConfigFileName    = "config.alloy"
	alloyVolumeName        = "velez_alloy_data"
	alloyVolumeTarget      = "/var/lib/alloy/data"
	dockerSocketBindPath   = "/var/run/docker.sock"
	cadvisorPort           = 8080
	trueLabelValue         = "true"
	schemeHTTP             = "http"
	schemeHTTPS            = "https"
	httpSchemePrefix       = "http://"
)
