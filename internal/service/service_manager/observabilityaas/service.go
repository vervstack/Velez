// Package observabilityaas implements Grafana, Loki, VictoriaMetrics and Tempo
// as label-derived AAS backends on top of the standard VervServices deploy path.
package observabilityaas

import (
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	maxServices          = 1_000_000
	labelTrue            = "true"
	defaultEndpointHost  = "localhost"
	protocolTCP          = "tcp"
	obsDataVolumeSuffix  = "-data"
	grafanaDashVolSuffix = "-dashboards"
)

type Deps struct {
	Storage         storage.Storage
	VervServices    service.VervServicesService
	Secrets         secrets.Store
	JobsEngine      jobs.Engine
	RuntimeResolver container_runtime.RuntimeResolver
	Docker          node_clients.Docker
	Provisioning    service.ProvisioningService
	AddressBook     service.AddressBook
	ConfigResolver  service.ServiceConfigResolver
}

type engineSpec struct {
	engine         string
	prefix         string
	markerLabel    string
	containerPort  int
	defaultPublish bool
	serviceNameOf  func(string) (string, error)
	bareNameOf     func(string) (string, error)
}

type backendCore struct {
	deps Deps
	spec engineSpec
}

type GrafanaService struct {
	core *backendCore
}

type LokiService struct {
	core *backendCore
}

type VictoriaMetricsService struct {
	core *backendCore
}

type TempoService struct {
	core *backendCore
}

var (
	_ service.GrafanaService         = (*GrafanaService)(nil)
	_ service.LokiService            = (*LokiService)(nil)
	_ service.VictoriaMetricsService = (*VictoriaMetricsService)(nil)
	_ service.TempoService           = (*TempoService)(nil)

	grafanaEngineSpec = engineSpec{
		engine:         domain.ObservabilityEngineGrafana,
		prefix:         labels.GrafanaNamePrefix,
		markerLabel:    labels.GrafanaInstanceLabel,
		containerPort:  domain.GrafanaDefaultPort,
		defaultPublish: true,
		serviceNameOf:  domain.GrafanaServiceName,
		bareNameOf:     domain.GrafanaBareName,
	}
	lokiEngineSpec = engineSpec{
		engine:         domain.ObservabilityEngineLoki,
		prefix:         labels.LokiNamePrefix,
		markerLabel:    labels.LokiInstanceLabel,
		containerPort:  domain.LokiDefaultPort,
		defaultPublish: false,
		serviceNameOf:  domain.LokiServiceName,
		bareNameOf:     domain.LokiBareName,
	}
	victoriaMetricsEngineSpec = engineSpec{
		engine:         domain.ObservabilityEngineVictoriaMetrics,
		prefix:         labels.VictoriaMetricsNamePrefix,
		markerLabel:    labels.VictoriaMetricsInstanceLabel,
		containerPort:  domain.VictoriaMetricsDefaultPort,
		defaultPublish: false,
		serviceNameOf:  domain.VictoriaMetricsServiceName,
		bareNameOf:     domain.VictoriaMetricsBareName,
	}
	tempoEngineSpec = engineSpec{
		engine:         domain.ObservabilityEngineTempo,
		prefix:         labels.TempoNamePrefix,
		markerLabel:    labels.TempoInstanceLabel,
		containerPort:  domain.TempoDefaultPort,
		defaultPublish: false,
		serviceNameOf:  domain.TempoServiceName,
		bareNameOf:     domain.TempoBareName,
	}
)

func newBackendCore(deps Deps, spec engineSpec) *backendCore {
	return &backendCore{deps: deps, spec: spec}
}

func NewGrafana(deps Deps) *GrafanaService {
	return &GrafanaService{core: newBackendCore(deps, grafanaEngineSpec)}
}

func NewLoki(deps Deps) *LokiService {
	return &LokiService{core: newBackendCore(deps, lokiEngineSpec)}
}

func NewVictoriaMetrics(deps Deps) *VictoriaMetricsService {
	return &VictoriaMetricsService{core: newBackendCore(deps, victoriaMetricsEngineSpec)}
}

func NewTempo(deps Deps) *TempoService {
	return &TempoService{core: newBackendCore(deps, tempoEngineSpec)}
}
