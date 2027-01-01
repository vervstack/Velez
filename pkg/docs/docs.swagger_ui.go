package docs

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"path"

	swaggerui "github.com/Red-Sock/go-swagger-ui"
)

//go:embed all:swaggers
var swaggers embed.FS

const (
	BasePath    = "/docs/"
	swaggerPath = BasePath + "swaggers/"
)

func Swagger() (p string, handler http.HandlerFunc) {
	mux := http.NewServeMux()

	specUrls := []swaggerui.SpecURL{
		{
			Name: "AuthApi",
			URL:  path.Join(swaggerPath, "auth_api.swagger.json"),
		},
		{
			Name: "AutoUpdateApi",
			URL:  path.Join(swaggerPath, "auto_update_api.swagger.json"),
		},
		{
			Name: "ClickhouseApi",
			URL:  path.Join(swaggerPath, "clickhouse_api.swagger.json"),
		},
		{
			Name: "ContainerRegistryApi",
			URL:  path.Join(swaggerPath, "container_registry_api.swagger.json"),
		},
		{
			Name: "ControlPlaneApi",
			URL:  path.Join(swaggerPath, "control_plane_api.swagger.json"),
		},
		{
			Name: "CouchdbApi",
			URL:  path.Join(swaggerPath, "couchdb_api.swagger.json"),
		},
		{
			Name: "CronApi",
			URL:  path.Join(swaggerPath, "cron_api.swagger.json"),
		},
		{
			Name: "DindApi",
			URL:  path.Join(swaggerPath, "dind_api.swagger.json"),
		},
		{
			Name: "DmsApi",
			URL:  path.Join(swaggerPath, "dms_api.swagger.json"),
		},
		{
			Name: "GrafanaApi",
			URL:  path.Join(swaggerPath, "grafana_api.swagger.json"),
		},
		{
			Name: "HaproxyApi",
			URL:  path.Join(swaggerPath, "haproxy_api.swagger.json"),
		},
		{
			Name: "KafkaApi",
			URL:  path.Join(swaggerPath, "kafka_api.swagger.json"),
		},
		{
			Name: "LokiApi",
			URL:  path.Join(swaggerPath, "loki_api.swagger.json"),
		},
		{
			Name: "NetworkApi",
			URL:  path.Join(swaggerPath, "network_api.swagger.json"),
		},
		{
			Name: "ObservabilityApi",
			URL:  path.Join(swaggerPath, "observability_api.swagger.json"),
		},
		{
			Name: "PgaasApi",
			URL:  path.Join(swaggerPath, "pgaas_api.swagger.json"),
		},
		{
			Name: "RedisApi",
			URL:  path.Join(swaggerPath, "redis_api.swagger.json"),
		},
		{
			Name: "RunnersApi",
			URL:  path.Join(swaggerPath, "runners_api.swagger.json"),
		},
		{
			Name: "S3Api",
			URL:  path.Join(swaggerPath, "s3_api.swagger.json"),
		},
		{
			Name: "ServiceApi",
			URL:  path.Join(swaggerPath, "service_api.swagger.json"),
		},
		{
			Name: "SettingsApi",
			URL:  path.Join(swaggerPath, "settings_api.swagger.json"),
		},
		{
			Name: "Tasks",
			URL:  path.Join(swaggerPath, "tasks.swagger.json"),
		},
		{
			Name: "TempoApi",
			URL:  path.Join(swaggerPath, "tempo_api.swagger.json"),
		},
		{
			Name: "TransferApi",
			URL:  path.Join(swaggerPath, "transfer_api.swagger.json"),
		},
		{
			Name: "VelezApi",
			URL:  path.Join(swaggerPath, "velez_api.swagger.json"),
		},
		{
			Name: "VelezCommon",
			URL:  path.Join(swaggerPath, "velez_common.swagger.json"),
		},
		{
			Name: "VervClosedNetwork",
			URL:  path.Join(swaggerPath, "verv_closed_network.swagger.json"),
		},
		{
			Name: "VictoriaMetricsApi",
			URL:  path.Join(swaggerPath, "victoria_metrics_api.swagger.json"),
		},
		{
			Name: "WebserverApi",
			URL:  path.Join(swaggerPath, "webserver_api.swagger.json"),
		},
	}

	mux.Handle(BasePath, swaggerui.NewHandler(
		swaggerui.WithBasePath(BasePath),
		swaggerui.WithHTMLTitle("Swagger"),
		swaggerui.WithSpecURLs("AuthApi", specUrls),
		swaggerui.WithShowExtensions(true),
	))

	stripped, err := fs.Sub(swaggers, "swaggers")
	if err != nil {
		log.Fatal(err)
	}

	ffs := http.StripPrefix(swaggerPath, http.FileServer(http.FS(stripped)))
	mux.Handle(swaggerPath, ffs)

	return BasePath, mux.ServeHTTP
}
