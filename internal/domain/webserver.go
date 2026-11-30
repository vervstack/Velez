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

func WebServerConfigVolumeName(name string) string {
	return name + "_conf"
}
