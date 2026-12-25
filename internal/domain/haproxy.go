package domain

import (
	"time"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

const (
	HaproxyDefaultPort        = 5432
	HaproxyDefaultCouchdbPort = 5984
	HaproxyMaxPort            = 65535
	HaproxyConfigPath         = "/usr/local/etc/haproxy/haproxy.cfg"
	HaproxyBackendsMetaPath   = "/usr/local/etc/haproxy/velez-backends.json"
	HaproxyCouchdbEngineLabel = "couchdb"
)

type HaproxyInstance struct {
	Name                 string
	MasterPgInstance     string
	Port                 uint32
	Environment          string
	Status               string
	CreatedAt            time.Time
	Engine               velez_api.HaproxyEngine
	CouchdbBackendNames  []string
	ActiveCouchdbBackend string
}

func HaproxyServiceName(name string) string {
	return labels.HaproxyNamePrefix + name
}

func HaproxyConfigVolumeName(name string) string {
	return HaproxyServiceName(name) + "-config"
}
