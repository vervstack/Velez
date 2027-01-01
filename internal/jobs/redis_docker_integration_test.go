//go:build docker_it
// +build docker_it

package jobs_test

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	redisclient "go.vervstack.ru/Velez/internal/clients/redis"
	"go.vervstack.ru/Velez/internal/cluster/verv_closed_network"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/provisioning"
	"go.vervstack.ru/Velez/internal/service/service_manager/redisaas"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/internal/storage/local_storage"
)

const (
	redisITKeyValue = "survives-value"
)

func Test_RedisAAS_LifecycleReplicationSentinelStatelessAndDrop_RealDocker(t *testing.T) {
	h := newRedisItHarness(t)

	masterBare := "m" + redisRandHex(t, 4)
	replicaBare := "r" + redisRandHex(t, 4)
	masterService := "redis_" + masterBare
	replicaService := "redis_" + replicaBare
	envName := environments.DefaultEnvironmentName

	h.trackService(masterService, replicaService)
	t.Cleanup(func() { dumpGroupContainersOnFailure(t, h.cli, []string{masterBare}) })

	ctx := t.Context()

	createReq := &velez_api.CreateRedisInstance_Request{
		Name:            masterBare,
		Environment:     &envName,
		IsPortPublished: boolPtrRedis(true),
	}
	createResp, err := h.redis.CreateInstance(ctx, createReq)
	require.NoError(t, err)
	require.Equal(t, masterService, createResp.GetEntityId())
	require.Equal(t, jobs.CreateRedisInstanceAction, createResp.GetAction())
	require.Equal(t, masterBare, createReq.GetName(), "caller request must not be mutated")
	require.Equal(t, envName, createReq.GetEnvironment())

	awaitRedisTask(t, ctx, h.jobsEngine, createResp.GetEntityId(), createResp.GetAction(), true)

	list, err := h.redis.ListInstances(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(1), list.GetTotal(), "standalone create makes one node, not replicas or sentinels")

	inst := findRedisInstancePb(list.GetInstances(), masterService)
	require.NotNil(t, inst)
	require.Equal(t, masterBare, inst.GetDisplayName())
	require.Equal(t, masterBare, inst.GetGroup())
	require.Equal(t, domain.RedisRoleMaster, inst.GetRole())
	require.Equal(t, uint32(domain.RedisDefaultPort), inst.GetPort())
	require.NotNil(t, inst.GetExposedPort())
	require.NotZero(t, inst.GetExposedPort())
	require.NotNil(t, inst.GetCreatedAt())

	creds, err := h.redis.GetInstanceCredentials(ctx, masterBare)
	require.NoError(t, err)
	require.NotEmpty(t, creds.GetAdminPassword())
	require.NotEmpty(t, creds.GetInternalEndpoint())
	require.NotNil(t, creds.GetExternalEndpoint())
	require.Equal(t, domain.RedisRoleMaster, creds.GetRole())
	require.NotContains(t, creds.GetCurrentMasterEndpoint(), "://", "password or URL must never embed credentials in URLs")
	require.NotContains(t, creds.GetCurrentMasterEndpoint(), creds.GetAdminPassword())

	masterRoot := h.rootSummary(t, masterService)
	rt := h.runtime(t)

	_, exitCode, err := redisclient.Exec(ctx, rt, masterRoot.ID, creds.GetAdminPassword(), "SET", "k1", redisITKeyValue)
	require.NoError(t, err)
	require.Equal(t, 0, exitCode)

	// Duplicate create on an existing name is rejected cleanly.
	_, err = h.redis.CreateInstance(ctx, &velez_api.CreateRedisInstance_Request{Name: masterBare})
	require.ErrorIs(t, err, user_errors.ErrRedisInstanceAlreadyExists)

	targetName := masterService
	addReq := &velez_api.AddRedisNode_Request{
		Name:            replicaBare,
		TargetName:      &targetName,
		IsPortPublished: boolPtrRedis(false),
	}
	addResp, err := h.redis.AddNode(ctx, addReq)
	require.NoError(t, err)
	require.Equal(t, replicaService, addResp.GetEntityId())
	require.Equal(t, jobs.AddRedisNodeAction, addResp.GetAction())
	require.Equal(t, targetName, addReq.GetTargetName(), "caller AddRedisNode target must not be mutated")

	awaitRedisTask(t, ctx, h.jobsEngine, addResp.GetEntityId(), addResp.GetAction(), true)

	listAfterAdd, err := h.redis.ListInstances(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(2), listAfterAdd.GetTotal(), "Sentinel companions must not be listed as Redis instances")

	replicaInst := findRedisInstancePb(listAfterAdd.GetInstances(), replicaService)
	require.NotNil(t, replicaInst)
	require.Equal(t, replicaBare, replicaInst.GetDisplayName())
	require.Equal(t, domain.RedisRoleReplica, replicaInst.GetRole())
	require.Equal(t, masterBare, replicaInst.GetGroup())
	require.NotEmpty(t, replicaInst.GetMasterEndpoint())

	replicaRoot := h.rootSummary(t, replicaService)
	out, exitCode, err := redisclient.Exec(ctx, rt, replicaRoot.ID, creds.GetAdminPassword(), "GET", "k1")
	require.NoError(t, err)
	require.Equal(t, 0, exitCode)
	require.Equal(t, redisITKeyValue, strings.TrimSpace(string(out)), "replica must serve replicated key from master")

	roleOut, _, err := redisclient.Exec(ctx, rt, replicaRoot.ID, creds.GetAdminPassword(), "ROLE")
	require.NoError(t, err)
	require.Contains(t, string(roleOut), "slave")

	assertRedisTopologyAndStateless(
		t, ctx, h, masterBare, masterService, replicaBare, replicaService, creds.GetAdminPassword(),
	)

	// Drop replica: removes replica container + its Sentinel + replica volume + replica secret, never master data.
	dropReplicaResp, err := h.redis.DropInstance(ctx, replicaBare)
	require.NoError(t, err)
	require.Equal(t, jobs.DropRedisInstanceAction, dropReplicaResp.GetAction())
	awaitRedisTask(t, ctx, h.jobsEngine, dropReplicaResp.GetEntityId(), dropReplicaResp.GetAction(), true)

	_, replicaStillThere, inspectErr := h.runtime(t).InspectAny(ctx, replicaRoot.ID)
	require.NoError(t, inspectErr)
	require.False(t, replicaStillThere, "replica root container must be removed by drop")

	for _, s := range h.groupSentinels(t, masterBare) {
		require.Equal(t, masterService, s.Labels[labels.VervServiceLabel], "only master Sentinel remains")
	}

	masterVal, code, err := redisclient.Exec(ctx, rt, masterRoot.ID, creds.GetAdminPassword(), "GET", "k1")
	require.NoError(t, err)
	require.Equal(t, 0, code)
	require.Equal(t, redisITKeyValue, strings.TrimSpace(string(masterVal)), "dropping replica must not delete master data")

	_, secErr := h.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(replicaBare))
	require.ErrorIs(t, secErr, user_errors.ErrSecretNotFound)

	// Drop master removes its remaining container, Sentinel and secret.
	dropMasterResp, err := h.redis.DropInstance(ctx, masterService)
	require.NoError(t, err)
	awaitRedisTask(t, ctx, h.jobsEngine, dropMasterResp.GetEntityId(), dropMasterResp.GetAction(), true)

	require.Empty(t, h.groupSentinels(t, masterBare))

	masterList := h.groupSentinels(t, "nonexistent-group")
	require.Empty(t, masterList)

	_, secErr = h.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(masterBare))
	require.ErrorIs(t, secErr, user_errors.ErrSecretNotFound)
}

func assertRedisTopologyAndStateless(
	t *testing.T, ctx context.Context, h *redisItHarness,
	masterBare, masterService, replicaBare, replicaService, password string,
) {
	t.Helper()

	rt := h.runtime(t)
	sentinels := h.groupSentinels(t, masterBare)
	require.Len(t, sentinels, 2, "one independent Sentinel companion per group Redis node")

	seenSentinelFor := map[string]bool{}

	for _, sentinel := range sentinels {
		info, inspectErr := h.cli.ContainerInspect(ctx, sentinel.ID)
		require.NoError(t, inspectErr)
		require.NotContains(t, string(info.HostConfig.NetworkMode), "container:")
		require.Empty(t, info.Config.Labels[labels.RedisInstanceLabel])
		require.Empty(t, info.Config.Labels[labels.Sidecar])
		require.NotEmpty(t, info.Config.Labels[labels.RedisSentinelLabel])
		require.NotEmpty(t, info.Config.Labels[labels.RedisSentinelForLabel])

		seenSentinelFor[info.Config.Labels[labels.RedisSentinelForLabel]] = true

		masterFromSentinel, masterErr := redisclient.SentinelMasterEndpoint(ctx, rt, sentinel.ID, password)
		require.NoError(t, masterErr)
		require.NotEmpty(t, masterFromSentinel)
		require.NotContains(t, masterFromSentinel, "127.0.0.1")
	}

	require.Equal(t, map[string]bool{masterService: true, replicaService: true}, seenSentinelFor)

	replicaSentinelID := ""
	peerObserverID := ""

	for _, s := range sentinels {
		if s.Labels[labels.RedisSentinelForLabel] == replicaService {
			replicaSentinelID = s.ID
		} else {
			peerObserverID = s.ID
		}
	}

	require.NotEmpty(t, replicaSentinelID)
	require.NotEmpty(t, peerObserverID)

	replicaSentinelIP := inspectNetworkIP(t, h.cli, replicaSentinelID)
	require.Eventually(t, func() bool {
		peersOut, code, execErr := redisclient.Exec(
			ctx, rt, peerObserverID, password,
			"-p", "26379", "SENTINEL", "sentinels", domain.RedisSentinelMasterName,
		)

		return execErr == nil && code == 0 && strings.Contains(string(peersOut), replicaSentinelIP)
	}, 30*time.Second, 1*time.Second, "peer Sentinels should auto-discover via __sentinel__:hello")

	localStg2 := local_storage.New(h.realDocker, nil, h.cfg)
	secrets2 := secrets.New(localStg2)
	restartedSvc := redisaas.New(
		localStg2, h.vervServices, secrets2, h.jobsEngine, h.runtimes, h.realDocker,
		provisioning.New(h.jobsEngine), &verv_closed_network.DisabledVcnImpl{},
	)
	credsAfterRestart, err := restartedSvc.GetInstanceCredentials(ctx, masterBare)
	require.NoError(t, err)
	require.Equal(t, password, credsAfterRestart.GetAdminPassword())

	listAfterRestart, err := restartedSvc.ListInstances(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(2), listAfterRestart.GetTotal())

	topology, err := restartedSvc.GetTopology(ctx, replicaBare)
	require.NoError(t, err)
	require.Equal(t, masterBare, topology.GetGroup())
	require.Equal(t, domain.RedisSentinelMasterName, topology.GetSentinelMasterName())
	require.Len(t, topology.GetNodes(), 2)
	require.NotEmpty(t, topology.GetCurrentMasterEndpoint())
	require.NotContains(t, topology.GetCurrentMasterEndpoint(), password)
}

func inspectNetworkIP(t *testing.T, cli client.APIClient, containerID string) string {
	t.Helper()

	info, err := cli.ContainerInspect(t.Context(), containerID)
	require.NoError(t, err)

	for _, netInfo := range info.NetworkSettings.Networks {
		if netInfo != nil && netInfo.IPAddress != "" {
			return netInfo.IPAddress
		}
	}

	return ""
}

func findRedisInstancePb(list []*velez_api.RedisInstance, name string) *velez_api.RedisInstance {
	for _, item := range list {
		if item.GetName() == name {
			return item
		}
	}

	return nil
}

func Test_RedisOnboardingRealDocker(t *testing.T) {
	h := newRedisItHarness(t)
	ctx := t.Context()
	rt := h.runtime(t)
	envName := environments.DefaultEnvironmentName

	// Candidate A: plain redis:7.4 with NO password and a named /data volume + published host port.
	candA := createPlainRedisIt(t, ctx, h.cli, rt, "redis-it-cand-noauth-"+redisRandHex(t, 4), nil, nil, true)
	// Candidate B: plain redis:7.4 with REDIS_PASSWORD env and matching --requirepass.
	existingPw := "existing-pw-" + redisRandHex(t, 3)
	candB := createPlainRedisIt(
		t, ctx, h.cli, rt, "redis-it-cand-auth-"+redisRandHex(t, 4),
		[]string{"REDIS_PASSWORD=" + existingPw}, []string{"redis-server", "--requirepass", existingPw}, true,
	)

	// Candidate discovery: suggested pattern and candidate service type.
	listReq := &velez_api.ListContainers_Request{Environment: envName}
	containers, err := h.containerSvc.ListContainers(ctx, listReq)
	require.NoError(t, err)

	var foundA bool

	for _, c := range containers.GetContainers() {
		if strings.HasPrefix(c.GetId(), candA.id) || c.GetId() == candA.id {
			require.Equal(t, velez_api.ServicePattern_SERVICE_PATTERN_REDIS, c.GetSuggestedPattern())

			foundA = true
		}
	}

	require.True(t, foundA, "plain redis container should be listed with SUGGESTED_PATTERN_REDIS")

	// Candidate C: wrong password must fail before recreate and leave original running.
	wrongPw := "wrong-pw"
	candWrong := createPlainRedisIt(
		t, ctx, h.cli, rt, "redis-it-cand-wrongpw-"+redisRandHex(t, 4),
		[]string{"REDIS_PASSWORD=" + existingPw}, []string{"redis-server", "--requirepass", existingPw}, false,
	)

	_, _, err = redisclient.ExecInspected(ctx, rt, candWrong.id, existingPw, "SET", "wrongkey", "v")
	require.NoError(t, err)

	wrongBare := "onbad" + redisRandHex(t, 3)
	h.trackService("redis_" + wrongBare)

	wrongReq := buildRedisOnboardItRequest(candWrong.id, wrongBare, &wrongPw, candWrong.hostPort, envName)
	wrongResp, err := h.velezImpl.RegisterContainer(ctx, wrongReq)
	require.NoError(t, err)
	awaitRedisTask(t, ctx, h.jobsEngine, wrongResp.GetEntityId(), wrongResp.GetAction(), false)

	origWrongInfo, inspectErr := h.cli.ContainerInspect(ctx, candWrong.id)
	require.NoError(t, inspectErr)
	require.True(t, origWrongInfo.State.Running, "failed credential verification must leave original container running")
	require.Empty(t, origWrongInfo.Config.Labels[labels.RedisInstanceLabel])

	pendingRefs, err := h.secrets.ListRefs(ctx, domain.SecretScopeRedisOnboardingPending, "")
	require.NoError(t, err)
	require.Empty(t, pendingRefs, "failed onboarding rolls back pending redis secret")

	// Onboard A: blank password -> backend generates, applies requirepass on recreate, keeps data and port.
	bareA := "onba" + redisRandHex(t, 3)
	h.trackService("redis_" + bareA)

	reqA := buildRedisOnboardItRequest(candA.id, bareA, nil, candA.hostPort, envName)
	respA, err := h.velezImpl.RegisterContainer(ctx, reqA)
	require.NoError(t, err)
	require.Empty(t, reqA.GetServiceName(), "caller RegisterContainer request must not be mutated")
	awaitRedisTask(t, ctx, h.jobsEngine, respA.GetEntityId(), respA.GetAction(), true)

	assertOnboardedRedisIt(t, ctx, h, bareA, "", "survives-value", candA.hostPort)

	// Onboard B: blank field falls back to env REDIS_PASSWORD.
	bareB := "onbb" + redisRandHex(t, 3)
	h.trackService("redis_" + bareB)

	reqB := buildRedisOnboardItRequest(candB.id, bareB, nil, candB.hostPort, envName)

	reqB.ServiceName = "redis_" + bareB

	previewReq := &velez_api.PreviewRegisterContainer_Request{
		ContainerId: candB.id, Environment: envName,
		ServiceName: "redis_" + bareB, RegisterRequest: reqB,
	}
	previewResp, previewErr := h.velezImpl.PreviewRegisterContainer(ctx, previewReq)
	require.NoError(t, previewErr)
	require.NotEmpty(t, previewResp.GetPreviewToken())

	reqB.PreviewToken = previewResp.GetPreviewToken()

	respB, err := h.velezImpl.RegisterContainer(ctx, reqB)
	require.NoError(t, err)
	awaitRedisTask(t, ctx, h.jobsEngine, respB.GetEntityId(), respB.GetAction(), true)

	assertOnboardedRedisIt(t, ctx, h, bareB, existingPw, "survives-value", candB.hostPort)

	list, err := h.redis.ListInstances(ctx)
	require.NoError(t, err)
	require.NotNil(t, findRedisInstancePb(list.GetInstances(), "redis_"+bareA))
	require.NotNil(t, findRedisInstancePb(list.GetInstances(), "redis_"+bareB))

	pendingAfter, err := h.secrets.ListRefs(ctx, domain.SecretScopeRedisOnboardingPending, "")
	require.NoError(t, err)
	require.Empty(t, pendingAfter)
}

type plainRedisFixture struct {
	id       string
	hostPort uint32
}

func createPlainRedisIt(
	t *testing.T, ctx context.Context, cli client.APIClient, rt container_runtime.ContainerRuntime,
	name string, envVars, cmd []string, withVolume bool,
) plainRedisFixture {
	t.Helper()

	portProto := nat.Port("6379/tcp")
	exposed := nat.PortSet{portProto: {}}
	bindings := nat.PortMap{portProto: []nat.PortBinding{{HostIP: "127.0.0.1", HostPort: ""}}}

	containerLabels := map[string]string{"velez.test.redis-fixture": name}
	cfg := &container.Config{
		Image: "redis:7.4", Env: envVars, Labels: containerLabels, ExposedPorts: exposed,
	}

	if len(cmd) > 0 {
		cfg.Cmd = cmd
	}

	hostConfig := &container.HostConfig{PortBindings: bindings}

	var volumeName string

	if withVolume {
		volumeName = name + "-vol"

		mounts := []mount.Mount{{Type: mount.TypeVolume, Source: volumeName, Target: "/data"}}

		hostConfig.Mounts = mounts
	}

	created, err := cli.ContainerCreate(ctx, cfg, hostConfig, nil, nil, name)
	require.NoError(t, err)

	err = cli.ContainerStart(ctx, created.ID, container.StartOptions{})
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = cli.ContainerRemove(context.Background(), created.ID, container.RemoveOptions{Force: true})
	})

	pw := ""

	for _, e := range envVars {
		if v, ok := strings.CutPrefix(e, "REDIS_PASSWORD="); ok {
			pw = v
		}
	}

	require.Eventually(t, func() bool {
		out, code, execErr := redisclient.ExecInspected(ctx, rt, created.ID, pw, "PING")

		return execErr == nil && code == 0 && strings.TrimSpace(string(out)) == "PONG"
	}, 30*time.Second, 500*time.Millisecond, "plain Redis fixture did not become ready")

	if pw != "" {
		_, _, err = redisclient.ExecInspected(ctx, rt, created.ID, pw, "SET", "preexisting", redisITKeyValue)
		require.NoError(t, err)
	} else {
		_, _, err = redisclient.ExecInspected(ctx, rt, created.ID, "", "SET", "preexisting", redisITKeyValue)
		require.NoError(t, err)
	}

	info, err := cli.ContainerInspect(ctx, created.ID)
	require.NoError(t, err)

	bound := info.NetworkSettings.Ports[portProto]
	require.NotEmpty(t, bound)

	hp := atoiIt(t, bound[0].HostPort)

	return plainRedisFixture{id: created.ID, hostPort: hp}
}

func buildRedisOnboardItRequest(
	containerID, bare string, password *string, hostPort uint32, envName string,
) *velez_api.RegisterContainer_Request {
	rp := &velez_api.RegisterContainer_Request_RedisPattern{
		InstanceName:  bare,
		AdminPassword: password,
	}

	port := &velez_api.Port{
		ServicePortNumber: domain.RedisDefaultPort,
		Protocol:          velez_api.Port_tcp,
		ExposedTo:         &hostPort,
	}

	return &velez_api.RegisterContainer_Request{
		ContainerId: containerID,
		Environment: envName,
		Pattern:     &velez_api.RegisterContainer_Request_Redis{Redis: rp},
		Ports:       []*velez_api.Port{port},
	}
}

func assertOnboardedRedisIt(
	t *testing.T, ctx context.Context, h *redisItHarness, bare, expectedPw, wantKeyVal string, wantPort uint32,
) {
	t.Helper()

	serviceName := "redis_" + bare
	root := h.rootSummary(t, serviceName)
	rt := h.runtime(t)

	creds, err := h.redis.GetInstanceCredentials(ctx, bare)
	require.NoError(t, err)
	require.NotEmpty(t, creds.GetAdminPassword())

	if expectedPw != "" {
		require.Equal(t, expectedPw, creds.GetAdminPassword())
	}

	info, err := h.cli.ContainerInspect(ctx, root.ID)
	require.NoError(t, err)
	require.Equal(t, root.ID, info.ID)
	require.Equal(t, "true", root.Labels[labels.CreatedWithVelezLabel])

	ok, err := redisclient.Ping(ctx, rt, root.ID, creds.GetAdminPassword())
	require.NoError(t, err)
	require.True(t, ok)

	okNoAuth, err := redisclient.Ping(ctx, rt, root.ID, "")
	require.NoError(t, err)
	require.False(t, okNoAuth, "onboarded Redis must enforce requirepass after recreate")

	out, code, err := redisclient.Exec(ctx, rt, root.ID, creds.GetAdminPassword(), "GET", "preexisting")
	require.NoError(t, err)
	require.Equal(t, 0, code)
	require.Equal(t, wantKeyVal, strings.TrimSpace(string(out)), "data must survive onboarding recreation")

	gotPort := hostPortFromPorts(root.Ports)
	require.Equal(t, wantPort, gotPort, "published port must survive onboarding")
	require.NotNil(t, creds.GetExternalEndpoint())

	svc, err := h.vervServices.Get(ctx, domain.GetServiceReq{Name: serviceName})
	require.NoError(t, err)
	require.Contains(t, svc.Labels, domain.LabelServiceRedis)

	finalSecret, err := h.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(bare))
	require.NoError(t, err)
	require.Equal(t, creds.GetAdminPassword(), finalSecret)
}

func hostPortFromPorts(portsList []container.Port) uint32 {
	for _, p := range portsList {
		if p.PrivatePort == domain.RedisDefaultPort && p.PublicPort != 0 {
			return uint32(p.PublicPort)
		}
	}

	return 0
}

func atoiIt(t *testing.T, s string) uint32 {
	t.Helper()

	n, err := strconv.ParseUint(s, 10, 32)
	require.NoError(t, err)

	return uint32(n)
}

func dumpGroupContainersOnFailure(t *testing.T, cli client.APIClient, groups []string) {
	t.Helper()

	if !t.Failed() {
		return
	}

	ctx := context.Background()

	for _, group := range groups {
		f := filters.NewArgs(filters.Arg("label", labels.RedisGroupLabel+"="+group))

		list, err := cli.ContainerList(ctx, container.ListOptions{All: true, Filters: f})
		if err != nil {
			continue
		}

		for _, c := range list {
			info, inspectErr := cli.ContainerInspect(ctx, c.ID)
			if inspectErr == nil {
				t.Logf("container %s state=%+v cmd=%v entry=%v", c.Names, info.State, info.Config.Cmd, info.Config.Entrypoint)
			}

			if info.State != nil && info.State.Health != nil {
				for _, hl := range info.State.Health.Log {
					t.Logf("HC %s exit=%d out=%s", c.Names, hl.ExitCode, strings.TrimSpace(hl.Output))
				}
			}
		}
	}
}

func Test_RedisAddNodeFromSourceEndpointAndPassword_RealDocker(t *testing.T) {
	h := newRedisItHarness(t)
	ctx := t.Context()
	rt := h.runtime(t)
	envName := environments.DefaultEnvironmentName
	masterBare := "m" + redisRandHex(t, 4)
	replicaBare := "ext" + redisRandHex(t, 4)
	masterService := "redis_" + masterBare
	replicaService := "redis_" + replicaBare
	h.trackService(masterService, replicaService)

	masterCreate := &velez_api.CreateRedisInstance_Request{
		Name: masterBare, Environment: &envName, IsPortPublished: boolPtrRedis(false),
	}
	_, err := h.redis.CreateInstance(ctx, masterCreate)
	require.NoError(t, err)
	awaitRedisTask(t, ctx, h.jobsEngine, masterService, jobs.CreateRedisInstanceAction, true)

	// Programmatic EnsureInstance is idempotent and does not enqueue a duplicate create.
	ensureResp, err := h.redis.EnsureInstance(ctx, masterCreate)
	require.NoError(t, err)
	require.Equal(t, masterService, ensureResp.GetEntityId())

	creds, err := h.redis.GetInstanceCredentials(ctx, masterBare)
	require.NoError(t, err)

	masterRoot := h.rootSummary(t, masterService)

	_, _, err = redisclient.Exec(ctx, rt, masterRoot.ID, creds.GetAdminPassword(), "SET", "extkey", "extval")
	require.NoError(t, err)

	masterInfo, err := h.cli.ContainerInspect(ctx, masterRoot.ID)
	require.NoError(t, err)

	masterIP := ""

	for _, netInfo := range masterInfo.NetworkSettings.Networks {
		if netInfo != nil && netInfo.IPAddress != "" {
			masterIP = netInfo.IPAddress

			break
		}
	}

	require.NotEmpty(t, masterIP)

	endpoint := net.JoinHostPort(masterIP, "6379")
	pwCopy := creds.GetAdminPassword()

	addReq := &velez_api.AddRedisNode_Request{
		Name:                 replicaBare,
		SourceMasterEndpoint: &endpoint,
		SourcePassword:       &pwCopy,
		IsPortPublished:      boolPtrRedis(false),
	}
	addResp, err := h.redis.AddNode(ctx, addReq)
	require.NoError(t, err)
	require.Equal(t, pwCopy, addReq.GetSourcePassword(), "caller source password pointer must not be mutated")

	awaitRedisTask(t, ctx, h.jobsEngine, addResp.GetEntityId(), addResp.GetAction(), true)

	taskRow, err := h.jobsEngine.Latest(ctx, replicaService, jobs.AddRedisNodeAction)
	require.NoError(t, err)
	require.True(t, taskRow.Valid)

	contextJSON := string(taskRow.V.Context.RawMessage)
	require.NotContains(t, contextJSON, pwCopy, "raw source password must never be in task JSON")
	require.NotContains(t, contextJSON, `"source_password"`)

	replicaRoot := h.rootSummary(t, replicaService)
	out, code, err := redisclient.Exec(ctx, rt, replicaRoot.ID, creds.GetAdminPassword(), "GET", "extkey")
	require.NoError(t, err)
	require.Equal(t, 0, code)
	require.Equal(t, "extval", strings.TrimSpace(string(out)))

	_, pendErr := h.secrets.Get(ctx, domain.RedisPendingPasswordSecretRef(replicaBare))
	require.ErrorIs(t, pendErr, user_errors.ErrSecretNotFound)

	list, err := h.redis.ListInstances(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(2), list.GetTotal(), "EnsureInstance must not have enqueued a duplicate master create")
}
