package jobs

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	redisclient "go.vervstack.ru/Velez/internal/clients/redis"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	redisSentinelConfigPath  = "/tmp/sentinel.conf"
	redisSentinelContainer   = "26379/tcp"
	redisMinGroupForSentinel = 2
	redisSentinelConfigMode  = 0o600
	sentinelNameSuffix       = "-sentinel"
)

type redisSentinelSpec struct {
	sentinelName    string
	nodeServiceName string
	group           string
	image           string
	networkName     string
	hostPort        uint32
}

func newRedisSentinelCreateRequest(spec redisSentinelSpec) container_runtime.ContainerCreateRequest {
	portProto := nat.Port(redisSentinelContainer)
	containerLabels := map[string]string{
		labels.VervServiceLabel:      spec.nodeServiceName,
		labels.RedisSentinelLabel:    spec.group,
		labels.RedisSentinelForLabel: spec.nodeServiceName,
		labels.RedisGroupLabel:       spec.group,
	}

	bindings := nat.PortMap{}
	if spec.hostPort != 0 {
		bindings[portProto] = []nat.PortBinding{{
			HostIP:   "0.0.0.0",
			HostPort: strconv.Itoa(int(spec.hostPort)),
		}}
	}

	cmd := []string{"redis-sentinel", redisSentinelConfigPath}
	config := &container.Config{
		Image:        spec.image,
		Cmd:          cmd,
		Labels:       containerLabels,
		ExposedPorts: nat.PortSet{portProto: {}},
	}

	networkMode := container.NetworkMode("")
	if spec.networkName != "" {
		networkMode = container.NetworkMode(spec.networkName)
	}

	hostConfig := &container.HostConfig{
		NetworkMode:   networkMode,
		PortBindings:  bindings,
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
	}

	return container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: config},
		HostConfig:    &container_runtime.HostConfig{HostConfig: hostConfig},
		ContainerName: spec.sentinelName,
	}
}

func sentinelQuorumSummaryOK(ctx context.Context, rt container_runtime.ContainerRuntime, id, password string) bool {
	out, exitCode, err := redisclient.Exec(
		ctx, rt, id, password, "-p", strconv.Itoa(domain.RedisSentinelPort),
		"SENTINEL", "ckquorum", domain.RedisSentinelMasterName,
	)
	if err != nil || exitCode != 0 {
		return false
	}

	return strings.Contains(string(out), "OK")
}

type ensureRedisSentinelsJob struct {
	nodeClients node_clients.NodeClients
	runtimes    container_runtime.RuntimeResolver
	secrets     secrets.Store
	newBare     string
	newService  string
	envName     string
	payload     *velez_api.AddRedisNodeTaskPayload
	createdIDs  []string
}

func (j *ensureRedisSentinelsJob) Do(ctx context.Context) error {
	j.createdIDs = nil

	groupRoots, err := j.listGroupRoots(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if len(groupRoots) < redisMinGroupForSentinel {
		return nil
	}

	rt, err := j.runtimes.Runtime(ctx, j.envName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	pw, err := j.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(j.newBare))
	if err != nil {
		return rerrors.Wrap(err)
	}

	networkName, image, err := j.resolveNetworkAndImage(ctx, rt)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, pullErr := rt.PullImage(ctx, image)
	if pullErr != nil {
		return rerrors.Wrap(pullErr, "error pulling redis sentinel image")
	}

	if j.payload.GetSentinelPortReservationId() == "" {
		j.payload.SentinelPortReservationId = uuid.NewString()
	}

	quorum := domain.RedisSentinelQuorum(len(groupRoots))
	masterHost := j.payload.GetMasterHost()
	masterPort := j.payload.GetMasterPort()

	if masterPort == 0 {
		masterPort = domain.RedisDefaultPort
	}

	portsManager := j.nodeClients.PortManager()
	sentinelIDs := make([]string, 0, len(groupRoots))

	for _, root := range groupRoots {
		j.applyRootAnnounce(ctx, rt, root, networkName, pw)

		sentinelID, createErr := j.ensureOneSentinel(
			ctx, rt, portsManager, root, networkName, image, masterHost, masterPort, quorum, pw,
		)
		if createErr != nil {
			return rerrors.Wrap(createErr)
		}

		sentinelIDs = append(sentinelIDs, sentinelID)
	}

	return waitForSentinelQuorum(ctx, rt, sentinelIDs, pw)
}

func (j *ensureRedisSentinelsJob) Rollback(ctx context.Context) error {
	rt, err := j.runtimes.Runtime(ctx, j.envName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, id := range j.createdIDs {
		removeErr := rt.Remove(ctx, id)
		if removeErr != nil {
			log.Ctx(ctx).Warn().Err(removeErr).Str("container", id).Msg("error rolling back new redis sentinel")
		}
	}

	j.createdIDs = nil

	return nil
}

func (j *ensureRedisSentinelsJob) listGroupRoots(ctx context.Context) ([]container.Summary, error) {
	rt, err := j.runtimes.Runtime(ctx, j.envName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	group := j.payload.GetGroup()

	groupReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.RedisGroupLabel: group}}

	summaries, err := rt.ListContainers(ctx, groupReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing group redis containers")
	}

	roots := make([]container.Summary, 0, len(summaries))
	seen := make(map[string]struct{})

	for _, summary := range summaries {
		l := summary.Labels
		if l[labels.RedisGroupLabel] != group ||
			l[labels.RedisInstanceLabel] == "" ||
			l[labels.RedisSentinelLabel] != "" ||
			l[labels.Sidecar] == vervConfigLabelEnabled {
			continue
		}

		if _, ok := seen[summary.ID]; ok {
			continue
		}

		seen[summary.ID] = struct{}{}

		roots = append(roots, summary)
	}

	return roots, nil
}

func (j *ensureRedisSentinelsJob) resolveNetworkAndImage(
	ctx context.Context, rt container_runtime.ContainerRuntime,
) (string, string, error) {
	rootSummary, found, err := findRedisRootSummary(ctx, rt, j.newService)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	image := domain.RedisSentinelImage
	if !found {
		return env.VervNetwork, image, nil
	}

	info, infoFound, err := rt.InspectAny(ctx, rootSummary.ID)
	if err != nil || !infoFound || info.Config == nil {
		return "", image, rerrors.Wrap(err)
	}

	if info.Config.Image != "" {
		image = info.Config.Image
	}

	networkName := redisSharedNetworkName(info)
	if networkName == "" {
		networkName = env.VervNetwork
	}

	return networkName, image, nil
}

func (j *ensureRedisSentinelsJob) applyRootAnnounce(
	ctx context.Context, rt container_runtime.ContainerRuntime, root container.Summary, networkName, password string,
) {
	info, found, err := rt.InspectAny(ctx, root.ID)
	if err != nil || !found {
		return
	}

	ip := redisNetworkIP(info, networkName)
	if ip == "" {
		return
	}

	out, exitCode, execErr := redisclient.Exec(ctx, rt, root.ID, password, "CONFIG", "SET", "replica-announce-ip", ip)
	if execErr != nil || exitCode != 0 {
		log.Ctx(ctx).Warn().
			Str("node", root.ID).
			Str("output", strings.TrimSpace(string(out))).
			Msg("best-effort redis replica-announce-ip config set failed")
	}
}

func (j *ensureRedisSentinelsJob) ensureOneSentinel(
	ctx context.Context,
	rt container_runtime.ContainerRuntime,
	portsManager ports.PortManager,
	root container.Summary,
	networkName, image, masterHost string,
	masterPort uint32,
	quorum int,
	pw string,
) (string, error) {
	nodeServiceName := root.Labels[labels.VervServiceLabel]
	group := root.Labels[labels.RedisGroupLabel]

	existingReq := &velez_api.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: nodeServiceName, labels.RedisSentinelLabel: group},
	}

	existing, listErr := rt.ListContainers(ctx, existingReq)
	if listErr != nil {
		return "", rerrors.Wrap(listErr)
	}

	for _, candidate := range existing {
		if isMatchingSentinel(candidate, nodeServiceName, group) {
			if candidate.State != container.StateRunning {
				startErr := rt.Start(ctx, candidate.ID)
				if startErr != nil {
					return "", rerrors.Wrap(startErr)
				}
			}

			return candidate.ID, nil
		}
	}

	res := ports.Reservation{
		Environment:  j.envName,
		ServiceName:  nodeServiceName + sentinelNameSuffix,
		DeploymentId: j.payload.GetSentinelPortReservationId(),
	}

	requestedHostPort := uint32(0)
	if nodeServiceName == j.newService && j.payload.GetSentinelExposedPort() != 0 {
		requestedHostPort = j.payload.GetSentinelExposedPort()
	}

	hostPort, holdErr := portsManager.ReservePort(ctx, res, requestedHostPort)
	if holdErr != nil {
		return "", rerrors.Wrap(portSelectionError(holdErr, requestedHostPort))
	}

	spec := redisSentinelSpec{
		sentinelName:    nodeServiceName + sentinelNameSuffix,
		nodeServiceName: nodeServiceName,
		group:           group,
		image:           image,
		networkName:     networkName,
		hostPort:        hostPort,
	}
	createReq := newRedisSentinelCreateRequest(spec)

	created, createErr := rt.ContainerCreate(ctx, createReq)
	if createErr != nil {
		portsManager.ReleaseReservedPort(res, hostPort)

		return "", rerrors.Wrap(createErr, "error creating sentinel container")
	}

	j.createdIDs = append(j.createdIDs, created.ID)

	id, err := j.configureAndStartSentinel(
		ctx, rt, created.ID, networkName, masterHost, masterPort, quorum, pw,
	)
	if err != nil {
		portsManager.ReleaseReservedPort(res, hostPort)

		return "", rerrors.Wrap(err)
	}

	portsManager.FinishReservedPort(res, hostPort, true)

	if nodeServiceName == j.newService {
		heldCopy := hostPort

		j.payload.SentinelExposedPort = &heldCopy
	}

	return id, nil
}

func (j *ensureRedisSentinelsJob) configureAndStartSentinel(
	ctx context.Context,
	rt container_runtime.ContainerRuntime,
	containerID, networkName, masterHost string,
	masterPort uint32,
	quorum int,
	pw string,
) (string, error) {
	info, found, inspectErr := rt.InspectAny(ctx, containerID)
	if inspectErr != nil || !found {
		return "", rerrors.Wrap(user_errors.ErrNoSuchContainer)
	}

	announceIP := redisNetworkIP(info, networkName)
	cfg := domain.RedisSentinelConfig{
		MasterHost:   masterHost,
		MasterPort:   masterPort,
		Password:     pw,
		Quorum:       quorum,
		AnnounceIP:   announceIP,
		AnnouncePort: domain.RedisSentinelPort,
		Port:         domain.RedisSentinelPort,
	}

	configContent := []byte(domain.RenderRedisSentinelConfig(cfg))

	err := rt.CopyToContainer(ctx, containerID, redisSentinelConfigPath, configContent, redisSentinelConfigMode)
	if err != nil {
		return "", rerrors.Wrap(err, "error writing sentinel config into container")
	}

	err = rt.Start(ctx, containerID)
	if err != nil {
		return "", rerrors.Wrap(err, "error starting sentinel container")
	}

	return containerID, nil
}

func isMatchingSentinel(s container.Summary, nodeServiceName, group string) bool {
	l := s.Labels

	return l[labels.VervServiceLabel] == nodeServiceName &&
		l[labels.RedisSentinelLabel] == group &&
		l[labels.RedisSentinelForLabel] == nodeServiceName &&
		l[labels.RedisInstanceLabel] == "" &&
		l[labels.Sidecar] != vervConfigLabelEnabled
}

func waitForSentinelQuorum(
	ctx context.Context, rt container_runtime.ContainerRuntime, sentinelIDs []string, password string,
) error {
	waitCtx, cancel := context.WithTimeout(ctx, redisSentinelWait)
	defer cancel()

	ticker := time.NewTicker(redisSentinelPoll)
	defer ticker.Stop()

	for {
		allReady := true

		for _, id := range sentinelIDs {
			out, exitCode, err := redisclient.Exec(
				waitCtx, rt, id, password, "-p", strconv.Itoa(domain.RedisSentinelPort), "PING",
			)
			if err != nil || exitCode != 0 || strings.TrimSpace(string(out)) != "PONG" {
				allReady = false

				break
			}
		}

		if allReady {
			masterOk := false

			for _, id := range sentinelIDs {
				_, masterErr := redisclient.SentinelMasterEndpoint(waitCtx, rt, id, password)
				if masterErr == nil {
					masterOk = true

					break
				}
			}

			if masterOk && sentinelQuorumSummaryOK(waitCtx, rt, sentinelIDs[0], password) {
				return nil
			}
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrRedisSentinelQuorum)
		case <-ticker.C:
		}
	}
}
