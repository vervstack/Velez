package jobs

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/resource_boxes"
)

const (
	redisUnitServiceName = "redis_cache"
	redisUnitBareName    = "cache"
	redisUnitDataPath    = "/data"
	redisUnitTestPort    = 16379
	redisUnitBoxSmall    = "small"
)

func TestRedisBuiltinCommandIsParserSafe(t *testing.T) {
	t.Parallel()

	files, err := builtin.Read("redis")
	require.NoError(t, err)

	descriptor, err := vervonomicon.MergeEnvironment(files, environments.DefaultEnvironmentName)
	require.NoError(t, err)

	require.Equal(t, domain.RedisStandaloneShellCommand(), descriptor.Deployment.App.Command)
	require.Len(t, strings.Split(descriptor.Deployment.App.Command, " "), 3)
}

func TestResolveRedisDescriptorOverlayAndNoSecretInDescriptor(t *testing.T) {
	t.Parallel()

	boxes := resource_boxes.NewStatic()

	for _, tc := range []struct {
		name    string
		publish bool
	}{
		{"unpublished internal", false},
		{"published host port", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			spec := redisDescriptorSpec{
				serviceName: redisUnitServiceName,
				bareName:    redisUnitBareName,
				group:       redisUnitBareName,
				role:        domain.RedisRoleReplica,
				masterRef:   "10.0.0.5:6379",
				environment: environments.DefaultEnvironmentName,
				box:         redisUnitBoxSmall,
				password:    "super-secret-plain-value",
				command:     domain.RedisReplicaShellCommand("10.0.0.5", 6379, "10.0.0.6", redisUnitTestPort),
				publish:     tc.publish,
				hostPort:    redisUnitTestPort,
			}

			descriptor, req, err := resolveRedisDescriptor(t.Context(), boxes, spec)
			require.NoError(t, err)

			require.Equal(t, redisUnitServiceName, req.GetName())
			require.Equal(t, redisUnitServiceName, req.GetLabels()[labels.RedisInstanceLabel])
			require.Equal(t, redisUnitServiceName, req.GetLabels()[labels.VervServiceLabel])
			require.Equal(t, redisUnitBareName, req.GetLabels()[labels.DisplayNameLabel])
			require.Equal(t, redisUnitBareName, req.GetLabels()[labels.RedisGroupLabel])
			require.Equal(t, domain.RedisRoleReplica, req.GetLabels()[labels.RedisRoleLabel])
			require.Equal(t, "10.0.0.5:6379", req.GetLabels()[labels.RedisMasterLabel])

			require.Equal(t, spec.password, req.GetEnv()[domain.RedisAdminPasswordEnv])
			require.NotNil(t, req.Command)

			rawDesc, err := json.Marshal(descriptor) //nolint:musttag
			require.NoError(t, err)
			require.NotContains(t, string(rawDesc), spec.password)

			volumeFound := false

			for _, vol := range req.GetSettings().GetVolumes() {
				if vol.GetContainerPath() == redisUnitDataPath {
					volumeFound = true

					require.Equal(t, redisUnitServiceName+domain.RedisVolumeSuffix, vol.GetVolumeName())
				}
			}

			require.True(t, volumeFound)

			if tc.publish {
				require.NotEmpty(t, req.GetSettings().GetPorts())
			} else {
				require.Empty(t, req.GetSettings().GetPorts())
			}

			require.NotNil(t, vervonomicon.EnvironmentNetworkBind(req))
		})
	}
}

func TestRedisTaskPayloadJSONRoundTrip(t *testing.T) {
	t.Parallel()

	box := redisUnitBoxSmall
	env := environments.DefaultEnvironmentName
	tt := true
	port := uint32(redisUnitTestPort)
	baseline := int64(4)

	createPayload := &velez_api.CreateRedisInstanceTaskPayload{
		Request: &velez_api.CreateRedisInstance_Request{
			Name: redisUnitBareName, Environment: &env, Box: &box, IsPortPublished: &tt, Port: &port,
		},
		PortReservationId: "res-1", ExposedPort: &port, DeployBaselineTaskId: &baseline,
	}
	createRaw, err := json.Marshal(createPayload)
	require.NoError(t, err)

	var createBack velez_api.CreateRedisInstanceTaskPayload

	require.NoError(t, json.Unmarshal(createRaw, &createBack))
	require.Equal(t, createPayload.GetExposedPort(), createBack.GetExposedPort())
	require.Equal(t, createPayload.GetRequest().GetBox(), createBack.GetRequest().GetBox())

	addPayload := &velez_api.AddRedisNodeTaskPayload{
		Request: &velez_api.AddRedisNode_Request{
			Name: "replica1", TargetName: &env, IsPortPublished: &tt,
		},
		PortReservationId: "res-2", ExposedPort: &port, Group: redisUnitBareName,
		MasterHost: "10.0.0.1", MasterPort: domain.RedisDefaultPort, PendingSecretOwner: redisUnitBareName, Environment: env,
	}
	addRaw, err := json.Marshal(addPayload)
	require.NoError(t, err)

	var addBack velez_api.AddRedisNodeTaskPayload

	require.NoError(t, json.Unmarshal(addRaw, &addBack))
	require.Equal(t, addPayload.GetMasterHost(), addBack.GetMasterHost())
	require.Equal(t, addPayload.GetGroup(), addBack.GetGroup())

	dropPayload := &velez_api.DropRedisInstanceTaskPayload{Name: redisUnitServiceName, Environment: env}
	dropRaw, err := json.Marshal(dropPayload)
	require.NoError(t, err)

	var dropBack velez_api.DropRedisInstanceTaskPayload

	require.NoError(t, json.Unmarshal(dropRaw, &dropBack))
	require.Equal(t, dropPayload.GetName(), dropBack.GetName())
}

func TestNewRedisSentinelCreateRequestTopologyAndLabels(t *testing.T) {
	t.Parallel()

	req := newRedisSentinelCreateRequest(redisSentinelSpec{
		sentinelName:    redisUnitServiceName + sentinelNameSuffix,
		nodeServiceName: redisUnitServiceName,
		group:           redisUnitBareName,
		image:           domain.RedisSentinelImage,
		networkName:     "verv",
		hostPort:        redisUnitTestPort + 1,
	})

	require.NotNil(t, req.Config)
	require.NotNil(t, req.HostConfig)

	labelsMap := req.Config.Labels
	require.Equal(t, redisUnitServiceName, labelsMap[labels.VervServiceLabel])
	require.Equal(t, redisUnitBareName, labelsMap[labels.RedisSentinelLabel])
	require.Equal(t, redisUnitServiceName, labelsMap[labels.RedisSentinelForLabel])
	require.Equal(t, redisUnitBareName, labelsMap[labels.RedisGroupLabel])
	require.Empty(t, labelsMap[labels.RedisInstanceLabel])
	require.Empty(t, labelsMap[labels.Sidecar])

	nm := string(req.HostConfig.NetworkMode)
	require.NotContains(t, nm, "container:")
	require.Equal(t, "verv", nm)

	require.Equal(t, []string{"redis-sentinel", redisSentinelConfigPath}, []string(req.Config.Cmd))
}

func TestRedisOnboardCommandAndReplicationParse(t *testing.T) {
	t.Parallel()

	info := container.InspectResponse{
		Config: &container.Config{
			Cmd: []string{"redis-server", "--appendonly", "yes", "--requirepass", "oldpw", "--maxmemory", "64mb"},
		},
	}

	cmd := redisOnboardCommand(info)
	require.Len(t, strings.Split(cmd, " "), 3)
	require.NotContains(t, cmd, "oldpw")
	require.Contains(t, cmd, "--maxmemory")

	shInfo := container.InspectResponse{
		Config: &container.Config{Cmd: []string{"sh", "-c", "exec redis-server --requirepass secret"}},
	}
	shCmd := redisOnboardCommand(shInfo)
	require.Contains(t, shCmd, `--requirepass${IFS}"$REDIS_PASSWORD"`)
	require.NotContains(t, shCmd, "secret")

	require.True(t, isRedisReplicaLinked("role:slave\nmaster_link_status:up\n"))
	require.False(t, isRedisReplicaLinked("role:slave\nmaster_link_status:down\n"))
	require.False(t, isRedisReplicaLinked("role:master\n"))
}
