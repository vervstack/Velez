package observabilityaas

import (
	"context"
	"net"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/metadata"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (s *GrafanaService) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetGrafanaInstanceCredentials_Response, error) {
	ref, err := s.core.findInstance(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	password, err := s.core.grafanaPasswordFor(ctx, ref)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.GetGrafanaInstanceCredentials_Response{
		AdminUsername:    domain.GrafanaDefaultAdminUser,
		AdminPassword:    password,
		InternalEndpoint: s.core.internalEndpointFor(ctx, ref),
		BrowserUrl:       s.core.browserURLFor(ctx, ref),
	}

	if external := s.core.externalEndpointFor(ctx, ref); external != "" {
		resp.ExternalEndpoint = &external
	}

	if vpn := s.core.vpnEndpointFor(ctx, ref); vpn != "" {
		resp.VpnEndpoint = &vpn
	}

	return resp, nil
}

func (s *LokiService) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetLokiInstanceCredentials_Response, error) {
	ref, err := s.core.findInstance(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.GetLokiInstanceCredentials_Response{
		InternalEndpoint: s.core.internalEndpointFor(ctx, ref),
	}

	if external := s.core.externalEndpointFor(ctx, ref); external != "" {
		resp.ExternalEndpoint = &external
	}

	if vpn := s.core.vpnEndpointFor(ctx, ref); vpn != "" {
		resp.VpnEndpoint = &vpn
	}

	return resp, nil
}

func (s *VictoriaMetricsService) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetVictoriaMetricsInstanceCredentials_Response, error) {
	ref, err := s.core.findInstance(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.GetVictoriaMetricsInstanceCredentials_Response{
		InternalEndpoint: s.core.internalEndpointFor(ctx, ref),
	}

	if external := s.core.externalEndpointFor(ctx, ref); external != "" {
		resp.ExternalEndpoint = &external
	}

	if vpn := s.core.vpnEndpointFor(ctx, ref); vpn != "" {
		resp.VpnEndpoint = &vpn
	}

	return resp, nil
}

func (s *TempoService) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetTempoInstanceCredentials_Response, error) {
	ref, err := s.core.findInstance(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	internalHostPort := s.core.internalHostPortFor(ctx, ref)

	host, _, splitErr := net.SplitHostPort(internalHostPort)
	if splitErr != nil {
		host = ref.serviceName
	}

	resp := &velez_api.GetTempoInstanceCredentials_Response{
		InternalEndpoint: "http://" + internalHostPort,
		OtlpGrpcEndpoint: net.JoinHostPort(host, strconv.Itoa(domain.TempoOtlpGrpcPort)),
		OtlpHttpEndpoint: "http://" + net.JoinHostPort(host, strconv.Itoa(domain.TempoOtlpHttpPort)),
	}

	if external := s.core.externalEndpointFor(ctx, ref); external != "" {
		resp.ExternalEndpoint = &external
	}

	if vpn := s.core.vpnEndpointFor(ctx, ref); vpn != "" {
		resp.VpnEndpoint = &vpn
	}

	return resp, nil
}

func (c *backendCore) grafanaPasswordFor(ctx context.Context, ref obsInstanceRef) (string, error) {
	var password string

	if c.deps.Secrets != nil {
		stored, err := c.deps.Secrets.Get(ctx, domain.GrafanaAdminPasswordSecretRef(ref.bareName))
		if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return "", rerrors.Wrap(err, "error reading grafana admin password")
		}

		password = stored
	}

	if password != "" {
		return password, nil
	}

	info, found, inspectErr := ref.runtime.InspectAny(ctx, ref.summary.ID)
	if inspectErr != nil {
		return "", rerrors.Wrap(inspectErr, "error inspecting grafana container for env password")
	}

	if found && info.Config != nil {
		password = parser.ToDockerEnv(info.Config.Env)[domain.GrafanaAdminPasswordEnv]
	}

	if password == "" {
		return "", rerrors.Wrap(user_errors.ErrGrafanaAdminPasswordNotFound)
	}

	if c.deps.Secrets != nil {
		putErr := c.deps.Secrets.Put(ctx, domain.GrafanaAdminPasswordSecretRef(ref.bareName), password)
		if putErr != nil {
			log.Ctx(ctx).Warn().Err(putErr).Str("instance", ref.serviceName).
				Msg("error caching grafana password back to secrets store")
		}
	}

	return password, nil
}

func (c *backendCore) internalEndpointFor(ctx context.Context, ref obsInstanceRef) string {
	return "http://" + c.internalHostPortFor(ctx, ref)
}

func (c *backendCore) internalHostPortFor(ctx context.Context, ref obsInstanceRef) string {
	fallback := net.JoinHostPort(ref.serviceName, strconv.Itoa(c.spec.containerPort))

	info, found, err := ref.runtime.InspectAny(ctx, ref.summary.ID)
	if err != nil || !found || info.NetworkSettings == nil {
		return fallback
	}

	for networkName := range info.NetworkSettings.Networks {
		if networkName == env.VervNetwork || strings.HasPrefix(networkName, env.VervNetwork+"_") {
			return fallback
		}
	}

	address, addrErr := ref.runtime.ContainerAddress(info, c.spec.containerPort)
	if addrErr == nil && address != "" {
		return address
	}

	return fallback
}

func (c *backendCore) externalEndpointFor(ctx context.Context, ref obsInstanceRef) string {
	hostPort := c.externalHostPort(ctx, ref)
	if hostPort == "" {
		return ""
	}

	return "http://" + hostPort
}

func (c *backendCore) externalHostPort(ctx context.Context, ref obsInstanceRef) string {
	if ref.exposedPort == 0 {
		return ""
	}

	host := c.environmentPublishedHost(ctx, ref.environment)
	if host == "" {
		host = obsHostFromMetadata(ctx)
	}

	if host == "" {
		host = defaultEndpointHost
	}

	return net.JoinHostPort(host, strconv.Itoa(int(ref.exposedPort)))
}

func (c *backendCore) environmentPublishedHost(ctx context.Context, envName string) string {
	if c.deps.Storage == nil {
		return ""
	}

	environment, err := environments.Resolve(ctx, c.deps.Storage.Environments(), envName)
	if err != nil {
		return ""
	}

	dockerHost := ""
	if c.deps.Docker != nil {
		dockerHost = c.deps.Docker.Host()
	}

	host := environment.PublishedHost(dockerHost)
	if host == "" {
		host = environment.RemoteHost(dockerHost)
	}

	return host
}

func (c *backendCore) browserURLFor(ctx context.Context, ref obsInstanceRef) string {
	if custom := c.customGrafanaBrowserURL(ctx, ref.serviceName); custom != "" {
		return custom
	}

	if external := c.externalEndpointFor(ctx, ref); external != "" {
		return external
	}

	return ""
}

func (c *backendCore) customGrafanaBrowserURL(ctx context.Context, serviceName string) string {
	obsStorage := storage.ObservabilityOf(c.deps.Storage)
	if obsStorage == nil {
		return ""
	}

	cfg, err := obsStorage.GetConfig(ctx)
	if err != nil {
		return ""
	}

	if cfg.GrafanaLink.ServiceName != serviceName {
		return ""
	}

	return strings.TrimSpace(cfg.GrafanaLink.BrowserURL)
}

func (c *backendCore) vpnEndpointFor(ctx context.Context, ref obsInstanceRef) string {
	if c.deps.AddressBook == nil {
		return ""
	}

	addresses, err := c.deps.AddressBook.Addresses(ctx, ref.serviceName, domain.WebUiAddressName)
	if err != nil {
		return ""
	}

	for _, address := range addresses {
		if address.Scope != velez_api.AddressScope_ADDRESS_SCOPE_VCN || address.Host == "" {
			continue
		}

		port := address.Port
		if port == 0 {
			port = uint32(c.spec.containerPort)
		}

		return "http://" + net.JoinHostPort(address.Host, strconv.Itoa(int(port)))
	}

	return ""
}

func obsHostFromMetadata(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}

	for _, key := range []string{"x-forwarded-host", ":authority"} {
		values := md.Get(key)
		if len(values) == 0 {
			continue
		}

		host := strings.TrimSpace(values[0])

		parsed, _, splitErr := net.SplitHostPort(host)
		if splitErr == nil {
			return parsed
		}

		return strings.Trim(host, "[]")
	}

	return ""
}
