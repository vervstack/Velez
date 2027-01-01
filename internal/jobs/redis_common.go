package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"maps"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	redisclient "go.vervstack.ru/Velez/internal/clients/redis"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	redisDescriptorName = "redis"
	redisDataVolumeKey  = "redis-data"
	redisPasswordBytes  = 24
	redisPingTimeout    = 60 * time.Second
	redisPingInterval   = 500 * time.Millisecond
	redisSentinelPoll   = time.Second
	redisSentinelWait   = 60 * time.Second
	redisTcpProtocol    = "tcp"
)

type redisDescriptorSpec struct {
	serviceName string
	bareName    string
	group       string
	role        string
	masterRef   string
	environment string
	box         string
	password    string
	command     string
	publish     bool
	hostPort    uint32
}

func generateRedisPassword() (string, error) {
	raw := make([]byte, redisPasswordBytes)

	_, err := rand.Read(raw)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return hex.EncodeToString(raw), nil
}

func resolveRedisDescriptor(
	ctx context.Context, boxes vervonomicon.BoxLookup, spec redisDescriptorSpec,
) (verv.Descriptor, *velez_api.CreateSmerd_Request, error) {
	files, err := builtin.Read(redisDescriptorName)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error reading builtin redis descriptor")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, spec.environment)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error merging redis environment overlay")
	}

	descriptor.Source = verv.SourceKindBuiltin
	if spec.box != "" {
		descriptor.Deployment.App.Box = spec.box
	}

	command := spec.command
	if command == "" {
		command = domain.RedisStandaloneShellCommand()
	}

	descriptor.Deployment.App.Command = command

	volumeNames := map[string]string{redisDataVolumeKey: spec.serviceName + domain.RedisVolumeSuffix}
	renameDescriptorVolumes(&descriptor, volumeNames)

	if !spec.publish {
		descriptor.Deployment.App.Ports = nil
	} else {
		exposeDescriptorPorts(&descriptor, map[int]uint32{domain.RedisDefaultPort: spec.hostPort})
	}

	resolver := vervonomicon.NewBoxResolver(boxes)

	req, err := resolver.ResolveRequest(ctx, descriptor, spec.environment, "")
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrap(err, "error resolving redis deploy request")
	}

	req.Name = spec.serviceName
	req.Environment = spec.environment
	req.Command = &command

	if req.Labels == nil {
		req.Labels = make(map[string]string)
	}

	req.Labels[labels.VervServiceLabel] = spec.serviceName
	req.Labels[labels.DisplayNameLabel] = spec.bareName
	req.Labels[labels.RedisInstanceLabel] = spec.serviceName
	req.Labels[labels.RedisGroupLabel] = spec.group
	req.Labels[labels.RedisRoleLabel] = spec.role

	if spec.masterRef != "" {
		req.Labels[labels.RedisMasterLabel] = spec.masterRef
	}

	req.Env = maps.Clone(req.GetEnv())
	setRequestEnv(req, map[string]string{domain.RedisAdminPasswordEnv: spec.password})
	vervonomicon.BindEnvironmentNetwork(req)

	descriptor.Deployment.App.Labels = maps.Clone(req.GetLabels())

	return descriptor, req, nil
}

func findRedisRootSummary(
	ctx context.Context, rt container_runtime.ContainerRuntime, serviceName string,
) (container.Summary, bool, error) {
	listReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: serviceName}}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return container.Summary{}, false, rerrors.Wrap(err, "error listing containers by exact service label")
	}

	for _, summary := range summaries {
		l := summary.Labels
		if l[labels.VervServiceLabel] == serviceName &&
			l[labels.RedisInstanceLabel] != "" &&
			l[labels.RedisSentinelLabel] == "" &&
			l[labels.Sidecar] != vervConfigLabelEnabled {
			return summary, true, nil
		}
	}

	return container.Summary{}, false, nil
}

func readRedisPasswordFromEnv(info container.InspectResponse) string {
	if info.Config == nil {
		return ""
	}

	return parser.ToDockerEnv(info.Config.Env)[domain.RedisAdminPasswordEnv]
}

func resolveRedisPassword(
	ctx context.Context, store secrets.Store, rt container_runtime.ContainerRuntime, bare, containerID string,
) (string, error) {
	pw, err := store.Get(ctx, domain.RedisAdminPasswordSecretRef(bare))
	if err == nil && pw != "" {
		return pw, nil
	}

	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return "", rerrors.Wrap(err)
	}

	if containerID != "" {
		info, found, inspectErr := rt.InspectAny(ctx, containerID)
		if inspectErr != nil {
			return "", rerrors.Wrap(inspectErr)
		}

		if found {
			pw = readRedisPasswordFromEnv(info)
		}
	}

	if pw == "" {
		return "", rerrors.Wrap(user_errors.ErrRedisPasswordNotFound)
	}

	return pw, nil
}

func waitForRedisPing(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, password string,
) error {
	ctx, cancel := context.WithTimeout(ctx, redisPingTimeout)
	defer cancel()

	ticker := time.NewTicker(redisPingInterval)
	defer ticker.Stop()

	for {
		ok, err := redisclient.Ping(ctx, rt, containerID, password)
		if err == nil && ok {
			return nil
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(user_errors.ErrRedisNotReady)
		case <-ticker.C:
		}
	}
}

func redisNetworkIP(info container.InspectResponse, preferredNetwork string) string {
	if info.NetworkSettings == nil {
		return ""
	}

	if netInfo, ok := info.NetworkSettings.Networks[preferredNetwork]; ok && netInfo != nil && netInfo.IPAddress != "" {
		return netInfo.IPAddress
	}

	for name, netInfo := range info.NetworkSettings.Networks {
		if name == defaultBridgeNetwork || netInfo == nil || netInfo.IPAddress == "" {
			continue
		}

		return netInfo.IPAddress
	}

	return ""
}

func redisSharedNetworkName(info container.InspectResponse) string {
	if info.NetworkSettings == nil {
		return ""
	}

	for name := range info.NetworkSettings.Networks {
		if name == env.VervNetwork || strings.HasPrefix(name, env.VervNetwork+"_") {
			return name
		}
	}

	for name := range info.NetworkSettings.Networks {
		if name != defaultBridgeNetwork && name != hostNetwork && name != noneNetwork {
			return name
		}
	}

	return ""
}

func joinRedisEndpoint(host string, port uint32) string {
	if port == 0 {
		port = domain.RedisDefaultPort
	}

	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}
