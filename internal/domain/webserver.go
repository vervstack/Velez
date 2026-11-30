package domain

import (
	"time"
)

const (
	WebServerDefaultImage = "nginx:1.31.2"
	WebServerHTTPPort     = 80
	WebServerHTTPSPort    = 443
	WebServerMaxPort      = 65535
	WebServerConfigDir    = "/etc/nginx/conf.d"
	WebServerConfigPath   = "/etc/nginx/nginx.conf"
	WebServerConfigFile   = ".velez-nginx.conf"
	WebServerSampleFile   = "_sample.conf.disabled"
	// WebServerBaseConfigName is how the read-only base nginx.conf is exposed
	// through the config-editing API.
	WebServerBaseConfigName   = "nginx.conf"
	WebServerDisabledFileMark = ".disabled"
)

type WebServer struct {
	ContainerId       string
	IsAdopted         bool
	IsAdoptionPending bool
	IsBound           bool
	Name              string
	Image             string
	HTTPPort          uint32
	HTTPSPort         uint32
	Status            string
	CreatedAt         time.Time
	Environment       string
}

// WebServerConfigEntry is one nginx config file of a WebServer instance.
// FileName is the canonical site file name (e.g. "site.conf") regardless of
// the ".disabled" suffix on disk when the site is off.
type WebServerConfigEntry struct {
	FileName  string
	IsEnabled bool
	IsBase    bool
}

func WebServerConfigVolumeName(name string) string {
	return name + "_conf"
}
