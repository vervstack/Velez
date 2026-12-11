package velez_api_impl

import (
	"context"
	"net/http"

	"github.com/docker/docker/client"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/hardware"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/config"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/storage"
)

type Impl struct {
	velez_api.UnimplementedVelezAPIServer

	version        string
	availablePorts []int

	hardwareManager node_clients.HardwareManager
	cfgService      service.ConfigurationService
	smerdService    service.ContainerService
	imageVersions   service.ImageVersionsService
	vervServices    service.VervServicesService
	jobsEngine      jobs.Engine
	runtimes        container_runtime.RuntimeResolver
	portManager     ports.PortManager
	storage         *storage.Container
	secrets         secrets.Store

	dockerAPI client.APIClient
}

func NewImpl(
	cfg config.Config, srv service.Services, jobsEngine jobs.Engine, runtimes container_runtime.RuntimeResolver,
	portManager ports.PortManager,
) *Impl {
	return &Impl{
		version:         cfg.AppInfo.Version,
		availablePorts:  cfg.Environment.AvailablePorts,
		cfgService:      srv.ConfigurationService(),
		smerdService:    srv.SmerdManager(),
		imageVersions:   srv.ImageVersions(),
		vervServices:    srv.VervServices(),
		hardwareManager: hardware.New(cfg.Environment.NodeRegion),
		jobsEngine:      jobsEngine,
		runtimes:        runtimes,
		portManager:     portManager,
		storage:         srv.StorageContainer(),
		secrets:         srv.Secrets(),

		dockerAPI: srv.Docker().Client(),
	}
}

func (impl *Impl) Register(srv grpc.ServiceRegistrar) {
	velez_api.RegisterVelezAPIServer(srv, impl)
}

func (impl *Impl) Gateway(
	ctx context.Context,
	endpoint string,
	opts ...grpc.DialOption,
) (route string, handler http.Handler) {
	gwHTTPMux := runtime.NewServeMux()

	err := velez_api.RegisterVelezAPIHandlerFromEndpoint(
		ctx,
		gwHTTPMux,
		endpoint,
		opts,
	)
	if err != nil {
		log.Error().Err(err).Msg("error registering grpc2http handler")
	}

	return "/api/", gwHTTPMux
}
