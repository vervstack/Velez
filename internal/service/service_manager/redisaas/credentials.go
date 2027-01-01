package redisaas

import (
	"context"
	"net"
	"sort"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc/metadata"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	redisclient "go.vervstack.ru/Velez/internal/clients/redis"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	defaultEndpointHost = "localhost"
)

func (s *Service) GetInstanceCredentials(
	ctx context.Context, name string,
) (*velez_api.GetRedisInstanceCredentials_Response, error) {
	ref, err := s.findInstance(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	password, err := s.passwordForInstance(ctx, ref)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	roots, sentinels, err := s.groupContainers(ctx, ref.runtime, ref)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	resp := &velez_api.GetRedisInstanceCredentials_Response{
		AdminPassword:         password,
		InternalEndpoint:      s.internalEndpointFor(ctx, ref),
		Role:                  ref.role,
		Group:                 ref.group,
		CurrentMasterEndpoint: s.currentMasterEndpoint(ctx, ref, roots, sentinels, password),
		ReplicaEndpoints:      make([]string, 0),
		SentinelEndpoints:     make([]string, 0, len(sentinels)),
	}

	if external := s.externalEndpointFor(ctx, ref); external != "" {
		resp.ExternalEndpoint = &external
	}

	if vpn := s.vpnEndpointFor(ctx, ref); vpn != "" {
		resp.VpnEndpoint = &vpn
	}

	for _, node := range roots {
		if node.role == domain.RedisRoleReplica {
			resp.ReplicaEndpoints = append(resp.ReplicaEndpoints, s.internalEndpointFor(ctx, node))
		}
	}

	for _, sentinel := range sentinels {
		endpoint := s.sentinelSummaryEndpoint(ctx, ref.runtime, sentinel)

		resp.SentinelEndpoints = append(resp.SentinelEndpoints, endpoint)
	}

	sort.Strings(resp.GetSentinelEndpoints())

	return resp, nil
}

func (s *Service) GetTopology(ctx context.Context, name string) (*velez_api.GetRedisTopology_Response, error) {
	ref, err := s.findInstance(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	roots, sentinels, err := s.groupContainers(ctx, ref.runtime, ref)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	password, passErr := s.passwordForInstance(ctx, ref)
	if passErr != nil {
		log.Ctx(ctx).Warn().Err(passErr).Str("instance", ref.name).Msg("error resolving redis password for topology")
	}

	resp := &velez_api.GetRedisTopology_Response{
		Group:                 ref.group,
		Role:                  ref.role,
		CurrentMasterEndpoint: s.currentMasterEndpoint(ctx, ref, roots, sentinels, password),
		SentinelMasterName:    domain.RedisSentinelMasterName,
		Nodes:                 make([]*velez_api.RedisTopologyNode, 0, len(roots)),
	}

	for _, node := range roots {
		out := &velez_api.RedisTopologyNode{
			Name:        node.name,
			DisplayName: node.bareName,
			Role:        node.role,
			Endpoint:    s.internalEndpointFor(ctx, node),
			Status:      node.status,
		}

		resp.Nodes = append(resp.Nodes, out)
	}

	return resp, nil
}

func (s *Service) passwordForInstance(ctx context.Context, ref instanceRef) (string, error) {
	password, err := s.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(ref.bareName))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return "", rerrors.Wrap(err, "error reading redis admin password")
	}

	if password != "" {
		return password, nil
	}

	info, found, inspectErr := ref.runtime.InspectAny(ctx, ref.summary.ID)
	if inspectErr != nil {
		return "", rerrors.Wrap(inspectErr, "error inspecting redis container for env password")
	}

	if found && info.Config != nil {
		password = parser.ToDockerEnv(info.Config.Env)[domain.RedisAdminPasswordEnv]
	}

	if password == "" {
		return "", rerrors.Wrap(user_errors.ErrRedisPasswordNotFound)
	}

	putErr := s.secrets.Put(ctx, domain.RedisAdminPasswordSecretRef(ref.bareName), password)
	if putErr != nil {
		log.Ctx(ctx).Warn().Err(putErr).Str("instance", ref.name).Msg("error caching redis password back to secrets store")
	}

	return password, nil
}

func (s *Service) internalEndpointFor(ctx context.Context, ref instanceRef) string {
	fallback := net.JoinHostPort(ref.name, strconv.Itoa(domain.RedisDefaultPort))

	info, found, err := ref.runtime.InspectAny(ctx, ref.summary.ID)
	if err != nil || !found || info.NetworkSettings == nil {
		return fallback
	}

	for networkName := range info.NetworkSettings.Networks {
		if networkName == env.VervNetwork || strings.HasPrefix(networkName, env.VervNetwork+"_") {
			return fallback
		}
	}

	address, addrErr := ref.runtime.ContainerAddress(info, domain.RedisDefaultPort)
	if addrErr == nil && address != "" {
		return address
	}

	return fallback
}

func (s *Service) externalEndpointFor(ctx context.Context, ref instanceRef) string {
	if ref.exposedPort == 0 {
		return ""
	}

	environment, err := environments.Resolve(ctx, s.storage.Environments(), ref.environment)
	if err != nil {
		return ""
	}

	host := ""
	if s.docker != nil {
		host = environment.PublishedHost(s.docker.Host())
	}

	if host == "" {
		host = environment.RemoteHost(dockerHostOf(s))
	}

	if host == "" {
		host = hostFromMetadata(ctx)
	}

	if host == "" {
		host = defaultEndpointHost
	}

	return net.JoinHostPort(host, strconv.Itoa(int(ref.exposedPort)))
}

func dockerHostOf(s *Service) string {
	if s.docker == nil {
		return ""
	}

	return s.docker.Host()
}

func hostFromMetadata(ctx context.Context) string {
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

func (s *Service) currentMasterEndpoint(
	ctx context.Context, ref instanceRef, roots []instanceRef, sentinels []container.Summary, password string,
) string {
	fallback := ""

	for _, node := range roots {
		if node.role == domain.RedisRoleMaster {
			fallback = s.internalEndpointFor(ctx, node)

			break
		}
	}

	if fallback == "" {
		if ref.masterLabel != "" {
			fallback = ref.masterLabel
		} else {
			fallback = s.internalEndpointFor(ctx, ref)
		}
	}

	for _, sentinel := range sentinels {
		endpoint, err := redisclient.SentinelMasterEndpoint(ctx, ref.runtime, sentinel.ID, password)
		if err != nil {
			log.Ctx(ctx).Debug().Err(err).Str("sentinel", sentinel.ID).Msg("sentinel master query failed")

			continue
		}

		host, _, splitErr := net.SplitHostPort(endpoint)
		if splitErr == nil && (host == "127.0.0.1" || host == "::1" || host == defaultEndpointHost) {
			continue
		}

		return endpoint
	}

	return fallback
}

func (s *Service) sentinelSummaryEndpoint(
	ctx context.Context, rt container_runtime.ContainerRuntime, sentinel container.Summary,
) string {
	info, found, err := rt.InspectAny(ctx, sentinel.ID)
	if err == nil && found && info.NetworkSettings != nil {
		for _, netInfo := range info.NetworkSettings.Networks {
			if netInfo != nil && netInfo.IPAddress != "" {
				return net.JoinHostPort(netInfo.IPAddress, strconv.Itoa(domain.RedisSentinelPort))
			}
		}
	}

	if exposed := hostPort(sentinel, domain.RedisSentinelPort); exposed != 0 {
		return net.JoinHostPort(defaultEndpointHost, strconv.Itoa(int(exposed)))
	}

	return net.JoinHostPort(sentinel.Labels[labels.RedisSentinelForLabel], strconv.Itoa(domain.RedisSentinelPort))
}

func (s *Service) vpnEndpointFor(ctx context.Context, ref instanceRef) string {
	hostname, found := s.findVpnSidecarHostname(ctx, ref)
	if !found || s.vcnNodes == nil {
		return ""
	}

	ip := s.vpnIPv4ForHostname(ctx, hostname)
	if ip == "" {
		return ""
	}

	return net.JoinHostPort(ip, strconv.Itoa(domain.RedisDefaultPort))
}

func (s *Service) findVpnSidecarHostname(ctx context.Context, ref instanceRef) (string, bool) {
	listReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: ref.name}}

	summaries, err := ref.runtime.ListContainers(ctx, listReq)
	if err != nil {
		return "", false
	}

	sidecarName := ref.name + "-" + patterns.TailscaleSidecarSuffix
	defaultHostname := strings.ReplaceAll(sidecarName, "_", "-")

	for _, summary := range summaries {
		if summary.Labels[labels.Sidecar] != labelTrue {
			continue
		}

		if !summaryHasVirtualName(summary, sidecarName) {
			continue
		}

		return sidecarTSHostname(ctx, ref.runtime, summary.ID, defaultHostname), true
	}

	return "", false
}

func summaryHasVirtualName(summary container.Summary, expected string) bool {
	for _, name := range summary.Names {
		if strings.TrimPrefix(name, "/") == expected {
			return true
		}
	}

	return false
}

func sidecarTSHostname(
	ctx context.Context, rt container_runtime.ContainerRuntime, id, fallback string,
) string {
	info, found, inspectErr := rt.InspectAny(ctx, id)
	if inspectErr != nil || !found || info.Config == nil {
		return fallback
	}

	for _, entry := range info.Config.Env {
		if value, ok := strings.CutPrefix(entry, "TS_HOSTNAME="); ok && value != "" {
			return value
		}
	}

	return fallback
}

func (s *Service) vpnIPv4ForHostname(ctx context.Context, hostname string) string {
	nodes, err := s.vcnNodes.ListNodes(ctx)
	if err != nil {
		return ""
	}

	for _, node := range nodes {
		if node.Name != hostname {
			continue
		}

		for _, address := range node.IpAddresses {
			ip := net.ParseIP(address)
			if ip != nil && ip.To4() != nil {
				return ip.To4().String()
			}
		}
	}

	return ""
}
