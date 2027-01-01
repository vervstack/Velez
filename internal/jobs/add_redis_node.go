package jobs

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	redisclient "go.vervstack.ru/Velez/internal/clients/redis"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	AddRedisNodeAction   = "add_redis_node"
	addRedisNodeStepCap  = 7
	redisReplicationWait = 90 * time.Second
)

type addRedisNodeHandler struct {
	nodeClients node_clients.NodeClients
	storage     storage.Storage
	secrets     secrets.Store
	services    service.VervServicesService
	engine      Engine
	runtimes    container_runtime.RuntimeResolver
	addressBook service.AddressBook
}

func NewAddRedisNodeHandler(
	nodeClients node_clients.NodeClients,
	store storage.Storage,
	secretsStore secrets.Store,
	services service.VervServicesService,
	engine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &addRedisNodeHandler{
		nodeClients: nodeClients,
		storage:     store,
		secrets:     secretsStore,
		services:    services,
		engine:      engine,
		runtimes:    runtimes,
		addressBook: addressBook,
	}
}

func (h *addRedisNodeHandler) Action() string { return AddRedisNodeAction }
func (h *addRedisNodeHandler) NewContext() TaskContext {
	return &velez_api.AddRedisNodeTaskPayload{}
}

func (h *addRedisNodeHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.AddRedisNodeTaskPayload)
	if !ok {
		panic("add_redis_node: mismatched task context")
	}

	newBare, _ := domain.RedisBareName(p.GetRequest().GetName())
	newServiceName := labels.RedisNamePrefix + newBare
	envName := p.GetEnvironment()

	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	prepareStep := NamedJob{Name: "prepare_redis_node", Job: &prepareRedisNodeJob{
		secrets: h.secrets, runtimes: h.runtimes, payload: p, newBare: newBare, envName: envName,
	}}
	portsStep := NamedJob{Name: "resolve_redis_node_ports", Job: &resolveRedisNodePortsJob{
		manager: h.nodeClients.PortManager(), payload: p, newService: newServiceName, envName: envName,
	}}
	deployStep := NamedJob{Name: "deploy_redis_node", Job: &deployRedisNodeJob{
		boxes: h.storage.ResourceBoxes(), secrets: h.secrets, services: h.services, engine: h.engine,
		runtimes: h.runtimes, payload: p, newBare: newBare, newService: newServiceName, envName: envName,
	}}
	waitStep := NamedJob{Name: "wait_redis_node", Job: &waitRedisNodeJob{
		runtimes: h.runtimes, secrets: h.secrets, engine: h.engine,
		newBare: newBare, service: newServiceName, envName: envName, payload: p,
	}}
	sentinelStep := NamedJob{Name: "ensure_redis_sentinels", Job: &ensureRedisSentinelsJob{
		nodeClients: h.nodeClients, runtimes: h.runtimes, secrets: h.secrets,
		newBare: newBare, newService: newServiceName, envName: envName, payload: p,
	}}
	cleanupStep := NamedJob{Name: "cleanup_redis_pending_secret", Job: &cleanupRedisPendingSecretJob{
		store: h.secrets, payload: p,
	}}

	steps := make([]NamedJob, 0, addRedisNodeStepCap)

	steps = append(steps, prepareStep, portsStep, deployStep, waitStep, sentinelStep, cleanupStep)

	syncStep := NamedJob{Name: stepSyncAddresses, Job: &syncAddressesJob{
		addressBook: h.addressBook, root: staticRootService(newServiceName),
	}}

	return append(steps, syncStep)
}

func redisNodePublishRequested(r *velez_api.AddRedisNode_Request) bool {
	return r != nil && (r.GetIsPortPublished() || r.GetReplicaAnnounceHost() != "")
}

type redisSourceCredentials struct {
	password   string
	masterHost string
	masterPort uint32
	group      string
}

type targetRedisSource struct {
	group      string
	masterHost string
	masterPort uint32
	password   string
}

type prepareRedisNodeJob struct {
	secrets     secrets.Store
	runtimes    container_runtime.RuntimeResolver
	payload     *velez_api.AddRedisNodeTaskPayload
	newBare     string
	envName     string
	createdNode bool
}

func (j *prepareRedisNodeJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	if r == nil || j.newBare == "" {
		return rerrors.Wrap(user_errors.ErrRedisRequestRequired)
	}

	if j.payload.GetEnvironment() == "" {
		j.payload.Environment = j.envName
	}

	resolved, err := j.resolveSource(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.applyResolvedSource(resolved)

	ref := domain.RedisAdminPasswordSecretRef(j.newBare)
	_, getErr := j.secrets.Get(ctx, ref)

	j.createdNode = getErr != nil

	err = j.secrets.Put(ctx, ref, resolved.password)
	if err != nil {
		return rerrors.Wrap(err, "error storing new redis node password")
	}

	return nil
}

func (j *prepareRedisNodeJob) Rollback(ctx context.Context) error {
	if !j.createdNode {
		return nil
	}

	err := j.secrets.Delete(ctx, domain.RedisAdminPasswordSecretRef(j.newBare))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *prepareRedisNodeJob) applyResolvedSource(res redisSourceCredentials) {
	if j.payload.GetMasterHost() == "" {
		j.payload.MasterHost = res.masterHost
	}

	if j.payload.GetMasterPort() == 0 {
		j.payload.MasterPort = res.masterPort
	}

	if j.payload.GetGroup() == "" {
		j.payload.Group = res.group
	}
}

func (j *prepareRedisNodeJob) resolveSource(ctx context.Context) (redisSourceCredentials, error) {
	r := j.payload.GetRequest()

	rt, err := j.runtimes.Runtime(ctx, j.envName)
	if err != nil {
		return redisSourceCredentials{}, rerrors.Wrap(err)
	}

	out := redisSourceCredentials{
		masterHost: j.payload.GetMasterHost(),
		masterPort: j.payload.GetMasterPort(),
		group:      j.payload.GetGroup(),
	}

	if r.GetTargetName() != "" {
		tSource, targetErr := loadTargetRedisSource(ctx, j.secrets, rt, r.GetTargetName())
		if targetErr != nil {
			return redisSourceCredentials{}, rerrors.Wrap(targetErr)
		}

		if out.group == "" {
			out.group = tSource.group
		}

		if out.masterHost == "" {
			out.masterHost = tSource.masterHost
			out.masterPort = tSource.masterPort
		}

		out.password = tSource.password
	}

	src := strings.TrimSpace(r.GetSourceMasterEndpoint())
	if src != "" && j.payload.GetMasterHost() == "" {
		srcHost, srcPort, parseErr := domain.ParseRedisHostPort(src)
		if parseErr != nil {
			return redisSourceCredentials{}, rerrors.Wrap(parseErr)
		}

		out.masterHost = srcHost
		out.masterPort = srcPort
	}

	if out.masterPort == 0 {
		out.masterPort = domain.RedisDefaultPort
	}

	pw, pendingErr := j.pendingPassword(ctx)
	if pendingErr != nil {
		return redisSourceCredentials{}, rerrors.Wrap(pendingErr)
	}

	if pw != "" {
		out.password = pw
	}

	if out.password == "" {
		return redisSourceCredentials{}, rerrors.Wrap(user_errors.ErrRedisMasterPasswordRequired)
	}

	if out.group == "" {
		out.group = j.newBare
	}

	return out, nil
}

func (j *prepareRedisNodeJob) pendingPassword(ctx context.Context) (string, error) {
	owner := j.payload.GetPendingSecretOwner()
	if owner == "" {
		return "", nil
	}

	pw, err := j.secrets.Get(ctx, domain.RedisPendingPasswordSecretRef(owner))
	if err != nil {
		if rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return "", nil
		}

		return "", rerrors.Wrap(err)
	}

	return pw, nil
}

func loadTargetRedisSource(
	ctx context.Context, store secrets.Store, rt container_runtime.ContainerRuntime, targetName string,
) (targetRedisSource, error) {
	targetBare, err := domain.RedisBareName(targetName)
	if err != nil {
		return targetRedisSource{}, rerrors.Wrap(err)
	}

	targetService := labels.RedisNamePrefix + targetBare

	targetSummary, found, findErr := findRedisRootSummary(ctx, rt, targetService)
	if findErr != nil {
		return targetRedisSource{}, rerrors.Wrap(findErr)
	}

	if !found {
		return targetRedisSource{}, rerrors.Wrap(user_errors.ErrRedisInstanceNotFound)
	}

	info, _, inspectErr := rt.InspectAny(ctx, targetSummary.ID)
	if inspectErr != nil {
		return targetRedisSource{}, rerrors.Wrap(inspectErr)
	}

	netName := redisSharedNetworkName(info)
	masterHost := redisNetworkIP(info, netName)

	if masterHost == "" {
		masterHost = targetService
	}

	pw, passErr := resolveRedisPassword(ctx, store, rt, targetBare, targetSummary.ID)
	if passErr != nil {
		return targetRedisSource{}, rerrors.Wrap(passErr)
	}

	return targetRedisSource{
		group:      domain.RedisGroupFromLabels(targetSummary.Labels, targetBare),
		masterHost: masterHost,
		masterPort: domain.RedisDefaultPort,
		password:   pw,
	}, nil
}

type resolveRedisNodePortsJob struct {
	manager    ports.PortManager
	payload    *velez_api.AddRedisNodeTaskPayload
	newService string
	envName    string
}

func (j *resolveRedisNodePortsJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	if !redisNodePublishRequested(r) {
		return nil
	}

	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	if j.payload.ExposedPort != nil && j.payload.GetExposedPort() != 0 {
		return nil
	}

	holds := deployPortHolds{manager: j.manager}
	res := newPortReservation(j.envName, j.newService, j.payload.GetPortReservationId())

	held, err := holds.hold(ctx, res, r.GetPort())
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.ExposedPort = &held

	return nil
}

func (j *resolveRedisNodePortsJob) Rollback(_ context.Context) error {
	if j.payload.GetExposedPort() == 0 || j.payload.GetPortReservationId() == "" {
		return nil
	}

	holds := deployPortHolds{manager: j.manager}
	res := newPortReservation(j.envName, j.newService, j.payload.GetPortReservationId())
	holds.release(res, j.payload.GetExposedPort())

	return nil
}

type deployRedisNodeJob struct {
	boxes      vervonomicon.BoxLookup
	secrets    secrets.Store
	services   service.VervServicesService
	engine     Engine
	runtimes   container_runtime.RuntimeResolver
	payload    *velez_api.AddRedisNodeTaskPayload
	newBare    string
	newService string
	envName    string
}

func (j *deployRedisNodeJob) Do(ctx context.Context) error {
	pw, err := j.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(j.newBare))
	if err != nil {
		return rerrors.Wrap(err, "error reading new redis node password")
	}

	r := j.payload.GetRequest()
	masterPort := j.payload.GetMasterPort()

	if masterPort == 0 {
		masterPort = domain.RedisDefaultPort
	}

	announcePort := r.GetReplicaAnnouncePort()
	if announcePort == 0 {
		announcePort = domain.RedisDefaultPort
	}

	command := domain.RedisReplicaShellCommand(
		j.payload.GetMasterHost(), masterPort, r.GetReplicaAnnounceHost(), announcePort,
	)
	spec := redisDescriptorSpec{
		serviceName: j.newService,
		bareName:    j.newBare,
		group:       j.payload.GetGroup(),
		role:        domain.RedisRoleReplica,
		masterRef:   joinRedisEndpoint(j.payload.GetMasterHost(), masterPort),
		environment: j.envName,
		box:         r.GetBox(),
		password:    pw,
		command:     command,
		publish:     redisNodePublishRequested(r),
		hostPort:    j.payload.GetExposedPort(),
	}

	descriptor, req, err := resolveRedisDescriptor(ctx, j.boxes, spec)
	if err != nil {
		return rerrors.Wrap(err)
	}

	deploy := domain.CreateDeployReq{
		ServiceName:    j.newService,
		DisplayName:    j.newBare,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: req,
			PortReservationId:   j.payload.GetPortReservationId(),
		},
	}

	err = recordDeployBaseline(ctx, j.engine, j.payload, SmerdEntityID(j.envName, j.newService))
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.services.CreateNewDeploy(ctx, deploy)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *deployRedisNodeJob) Rollback(ctx context.Context) error {
	removeReq := domain.RemoveServiceReq{
		Name:                 j.newService,
		DropRunningInstances: true,
		Environment:          j.envName,
	}

	err := j.services.Remove(ctx, removeReq)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("service", j.newService).Msg("best-effort rollback of new redis node")
	}

	rt, rtErr := j.runtimes.Runtime(ctx, j.envName)
	if rtErr == nil {
		volumeName := j.newService + domain.RedisVolumeSuffix

		volErr := rt.RemoveVolume(ctx, volumeName)
		if volErr != nil {
			log.Ctx(ctx).Warn().Err(volErr).Str("volume", volumeName).Msg("best-effort rollback of new redis volume")
		}
	}

	return nil
}

type waitRedisNodeJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store
	engine   Engine
	newBare  string
	service  string
	envName  string
	payload  *velez_api.AddRedisNodeTaskPayload
}

func (j *waitRedisNodeJob) Do(ctx context.Context) error {
	err := waitForSmerdDeployAfter(
		ctx, j.engine, j.envName, j.service, j.payload.GetDeployBaselineTaskId(),
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.envName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	pw, err := j.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(j.newBare))
	if err != nil {
		return rerrors.Wrap(err)
	}

	summary, err := waitForRedisRootContainer(ctx, rt, j.service)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = waitForRedisPing(ctx, rt, summary.ID, pw)
	if err != nil {
		return rerrors.Wrap(err)
	}

	applyReplicaAnnounceIP(ctx, rt, summary.ID, pw)

	return waitForRedisReplication(ctx, rt, summary.ID, pw)
}

func waitForRedisReplication(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, password string,
) error {
	waitCtx, cancel := context.WithTimeout(ctx, redisReplicationWait)
	defer cancel()

	ticker := time.NewTicker(redisSentinelPoll)
	defer ticker.Stop()

	for {
		out, exitCode, execErr := redisclient.Exec(ctx, rt, containerID, password, "INFO", "replication")
		if execErr == nil && exitCode == 0 && isRedisReplicaLinked(string(out)) {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrRedisMasterUnreachable)
		case <-ticker.C:
		}
	}
}

func isRedisReplicaLinked(info string) bool {
	return strings.Contains(info, "role:slave") && strings.Contains(info, "master_link_status:up")
}

type cleanupRedisPendingSecretJob struct {
	store   secrets.Store
	payload *velez_api.AddRedisNodeTaskPayload
}

func (j *cleanupRedisPendingSecretJob) Do(ctx context.Context) error {
	owner := j.payload.GetPendingSecretOwner()
	if owner == "" {
		return nil
	}

	err := j.store.Delete(ctx, domain.RedisPendingPasswordSecretRef(owner))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err, "error deleting pending redis source password")
	}

	return nil
}

func applyReplicaAnnounceIP(
	ctx context.Context, rt container_runtime.ContainerRuntime, containerID, password string,
) {
	info, found, err := rt.InspectAny(ctx, containerID)
	if err != nil || !found {
		return
	}

	networkName := redisSharedNetworkName(info)
	ip := redisNetworkIP(info, networkName)

	if ip == "" {
		return
	}

	out, exitCode, execErr := redisclient.Exec(ctx, rt, containerID, password, "CONFIG", "SET", "replica-announce-ip", ip)
	if execErr != nil || exitCode != 0 {
		log.Ctx(ctx).Warn().
			Str("node", containerID).
			Str("output", strings.TrimSpace(string(out))).
			Msg("failed to set replica-announce-ip on new replica")
	}
}
