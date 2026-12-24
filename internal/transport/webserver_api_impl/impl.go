package webserver_api_impl

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service"
)

type Impl struct {
	velez_api.UnimplementedWebServerAPIServer

	webServerService service.WebServerService
	provisioning     service.ProvisioningService
	dnsHook          *dnsHook
}

func New(srv service.Services) *Impl {
	return &Impl{
		UnimplementedWebServerAPIServer: velez_api.UnimplementedWebServerAPIServer{},

		webServerService: srv.WebServer(),
		provisioning:     srv.Provisioning(),
		dnsHook:          &dnsHook{cron: srv.CronJobs()},
	}
}

func (impl *Impl) SetDnsChallengeService(d DnsChallengeService) { impl.dnsHook.dms = d }

func (impl *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterWebServerAPIServer(server, impl)
}

func (impl *Impl) Gateway(
	ctx context.Context,
	endpoint string,
	opts ...grpc.DialOption,
) (route string, handler http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterWebServerAPIHandlerFromEndpoint(
		ctx,
		mux,
		endpoint,
		opts,
	)
	if err != nil {
		log.Error().Err(err).Msg("error registering grpc2http handler")
	}

	routes := http.NewServeMux()
	routes.Handle("/api/webserver/acme/dns-hook", impl.dnsHook)
	routes.Handle("/api/webserver/", mux)

	return "/api/webserver/", routes
}
