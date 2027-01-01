package jobs

import (
	"bytes"
	_ "embed"
	"strings"

	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	grafanaDatasourcesProvisionPath = "/etc/grafana/provisioning/datasources/velez.yaml"
	grafanaDashboardsProvisionPath  = "/etc/grafana/provisioning/dashboards/velez.yaml"
	grafanaDashboardJSONDir         = "/etc/grafana/provisioning/dashboards/json"
	grafanaDashboardServicePath     = grafanaDashboardJSONDir + "/velez-service-overview.json"
	grafanaDashboardPostgresPath    = grafanaDashboardJSONDir + "/velez-postgres.json"

	grafanaDatasourceUIDLoki = "loki"
	grafanaDatasourceUIDVM   = "victoriametrics"
	grafanaDatasourceUIDTemp = "tempo"

	lokiConfigContainerPath  = "/etc/loki/local-config.yaml"
	tempoConfigContainerPath = "/etc/tempo.yaml"

	obsApplyEntityID             = "observability_config_apply"
	grafanaDatasourceAccessProxy = "proxy"
	grafanaMaxDatasources        = 3
	grafanaMaxCompanionJobs      = 6

	lokiLocalConfigYAML = `auth_enabled: false

server:
  http_listen_port: 3100
  http_listen_address: 0.0.0.0
  grpc_listen_port: 9096

common:
  instance_addr: 127.0.0.1
  path_prefix: /loki
  storage:
    filesystem:
      chunks_directory: /loki/chunks
      rules_directory: /loki/rules
  replication_factor: 1
  ring:
    kvstore:
      store: inmemory

schema_config:
  configs:
    - from: 2020-10-24
      store: tsdb
      object_store: filesystem
      schema: v13
      index:
        prefix: index_
        period: 24h

storage_config:
  tsdb_shipper:
    active_index_directory: /loki/tsdb-index
    cache_location: /loki/tsdb-cache

compactor:
  working_directory: /loki/compactor

limits_config:
  reject_old_samples: true
  reject_old_samples_max_age: 168h

analytics:
  reporting_enabled: false
`

	grafanaDashboardProviderYAML = `apiVersion: 1

providers:
  - name: velez
    orgId: 1
    folder: ""
    type: file
    disableDeletion: false
    updateIntervalSeconds: 10
    allowUiUpdates: true
    foldersFromFilesStructure: false
    options:
      path: /etc/grafana/provisioning/dashboards/json
`

	tempoConfigYAML = `server:
  http_listen_port: 3200
  http_listen_address: 0.0.0.0
  grpc_listen_port: 9095

distributor:
  receivers:
    otlp:
      protocols:
        grpc:
          endpoint: 0.0.0.0:4317
        http:
          endpoint: 0.0.0.0:4318

ingester:
  trace_idle_period: 1s
  max_block_duration: 5s

storage:
  trace:
    backend: local
    local:
      path: /var/tempo/blocks
    wal:
      path: /var/tempo/wal

compactor:
  compaction:
    block_retention: 48h

usage_report:
  reporting_enabled: false
`
)

var (
	//go:embed observability_aas_dashboards/velez-service-overview.json
	grafanaDashboardServiceJSON []byte

	//go:embed observability_aas_dashboards/velez-postgres.json
	grafanaDashboardPostgresJSON []byte
)

type grafanaDatasourceEndpoints struct {
	LokiURL  string
	VMURL    string
	TempoURL string
}

type grafanaDatasourceYAMLItem struct {
	Name      string `yaml:"name"`
	UID       string `yaml:"uid"`
	Type      string `yaml:"type"`
	Access    string `yaml:"access"`
	URL       string `yaml:"url"`
	IsDefault bool   `yaml:"isDefault"`
	Editable  bool   `yaml:"editable"`
}

type grafanaDatasourceFileYAML struct {
	APIVersion  int                         `yaml:"apiVersion"`
	Datasources []grafanaDatasourceYAMLItem `yaml:"datasources"`
}

func normalizeLokiURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func normalizeVMURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")

	trimmed = strings.TrimSuffix(trimmed, "/api/v1")

	return strings.TrimRight(trimmed, "/")
}

func normalizeTempoURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func buildGrafanaDatasourceYAML(eps grafanaDatasourceEndpoints) ([]byte, error) {
	items := make([]grafanaDatasourceYAMLItem, 0, grafanaMaxDatasources)

	if lokiURL := normalizeLokiURL(eps.LokiURL); lokiURL != "" {
		items = append(items, grafanaDatasourceYAMLItem{
			Name:      "Loki",
			UID:       grafanaDatasourceUIDLoki,
			Type:      "loki",
			Access:    grafanaDatasourceAccessProxy,
			URL:       lokiURL,
			IsDefault: false,
			Editable:  true,
		})
	}

	if vmURL := normalizeVMURL(eps.VMURL); vmURL != "" {
		items = append(items, grafanaDatasourceYAMLItem{
			Name:      "VictoriaMetrics",
			UID:       grafanaDatasourceUIDVM,
			Type:      "prometheus",
			Access:    grafanaDatasourceAccessProxy,
			URL:       vmURL,
			IsDefault: true,
			Editable:  true,
		})
	}

	if tempoURL := normalizeTempoURL(eps.TempoURL); tempoURL != "" {
		items = append(items, grafanaDatasourceYAMLItem{
			Name:      "Tempo",
			UID:       grafanaDatasourceUIDTemp,
			Type:      "tempo",
			Access:    grafanaDatasourceAccessProxy,
			URL:       tempoURL,
			IsDefault: false,
			Editable:  true,
		})
	}

	doc := grafanaDatasourceFileYAML{APIVersion: 1, Datasources: items}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, rerrors.Wrap(err, "error marshaling grafana datasource provisioning yaml")
	}

	return out, nil
}

func grafanaDatasourceUIDs(eps grafanaDatasourceEndpoints) []string {
	uids := make([]string, 0, grafanaMaxDatasources)

	if normalizeLokiURL(eps.LokiURL) != "" {
		uids = append(uids, grafanaDatasourceUIDLoki)
	}

	if normalizeVMURL(eps.VMURL) != "" {
		uids = append(uids, grafanaDatasourceUIDVM)
	}

	if normalizeTempoURL(eps.TempoURL) != "" {
		uids = append(uids, grafanaDatasourceUIDTemp)
	}

	return uids
}

func grafanaProvisioningPlain(datasourcesYAML []byte) []*velez_api.FileConfig {
	return []*velez_api.FileConfig{
		{Path: grafanaDatasourcesProvisionPath, Content: datasourcesYAML},
		{Path: grafanaDashboardsProvisionPath, Content: []byte(grafanaDashboardProviderYAML)},
		{Path: grafanaDashboardServicePath, Content: bytes.Clone(grafanaDashboardServiceJSON)},
		{Path: grafanaDashboardPostgresPath, Content: bytes.Clone(grafanaDashboardPostgresJSON)},
	}
}

func lokiConfigPlain() []*velez_api.FileConfig {
	return []*velez_api.FileConfig{
		{Path: lokiConfigContainerPath, Content: []byte(lokiLocalConfigYAML)},
	}
}

func tempoConfigPlain() []*velez_api.FileConfig {
	return []*velez_api.FileConfig{
		{Path: tempoConfigContainerPath, Content: []byte(tempoConfigYAML)},
	}
}
