package jobs

import (
	"context"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

type addClickhouseNodeHandler struct {
	nodeClients    node_clients.NodeClients
	dataStorage    storage.Storage
	secretsStore   secrets.Store
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	jobsEngine     Engine
	runtimes       container_runtime.RuntimeResolver
	addressBook    service.AddressBook
}

func NewAddClickhouseNodeHandler(
	nodeClients node_clients.NodeClients,
	dataStorage storage.Storage,
	secretsStore secrets.Store,
	vervServices service.VervServicesService,
	configResolver service.ServiceConfigResolver,
	jobsEngine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &addClickhouseNodeHandler{
		nodeClients:    nodeClients,
		dataStorage:    dataStorage,
		secretsStore:   secretsStore,
		vervServices:   vervServices,
		configResolver: configResolver,
		jobsEngine:     jobsEngine,
		runtimes:       runtimes,
		addressBook:    addressBook,
	}
}

func (h *addClickhouseNodeHandler) Action() string {
	return AddClickhouseNodeAction
}

func (h *addClickhouseNodeHandler) NewContext() TaskContext {
	return &velez_api.AddClickhouseNodeTaskPayload{}
}

func (h *addClickhouseNodeHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.AddClickhouseNodeTaskPayload)
	if !ok {
		panic("add_clickhouse_node: BuildJobs called with mismatched TaskContext type")
	}

	namedJobs := []NamedJob{
		{
			Name: "resolve_clickhouse_node_group",
			Job: &resolveAddClickhouseGroupJob{
				runtimes:     h.runtimes,
				vervServices: h.vervServices,
				payload:      payload,
			},
		},
		{
			Name: "ensure_clickhouse_node_secret",
			Job: &ensureAddClickhouseSecretJob{
				secretsStore: h.secretsStore,
				runtimes:     h.runtimes,
				payload:      payload,
			},
		},
		{
			Name: "resolve_clickhouse_node_ports",
			Job: &resolveAddClickhousePortsJob{
				ports:   deployPortHolds{manager: h.nodeClients.PortManager()},
				payload: payload,
			},
		},
		{
			Name: "update_group_clickhouse_config",
			Job: &updateGroupClickhouseConfigJob{
				secretsStore: h.secretsStore,
				runtimes:     h.runtimes,
				payload:      payload,
			},
		},
		{
			Name: "deploy_clickhouse_node",
			Job: &deployAddClickhouseNodeJob{
				boxes:          h.dataStorage.ResourceBoxes(),
				secretsStore:   h.secretsStore,
				vervServices:   h.vervServices,
				configResolver: h.configResolver,
				jobsEngine:     h.jobsEngine,
				runtimes:       h.runtimes,
				payload:        payload,
			},
		},
		{
			Name: "wait_clickhouse_node_deploy",
			Job: &waitAddClickhouseDeployJob{
				jobsEngine: h.jobsEngine,
				payload:    payload,
			},
		},
		{
			Name: "join_clickhouse_keeper",
			Job:  &joinClickhouseKeeperJob{runtimes: h.runtimes, secretsStore: h.secretsStore, payload: payload},
		},
		{
			Name: "wait_clickhouse_node_ready",
			Job: &waitAddClickhouseReadyJob{
				runtimes: h.runtimes,
				secrets:  h.secretsStore,
				payload:  payload,
			},
		},
	}

	if addClickhouseRole(payload.GetRequest()) == domain.ClickhouseRoleReplica {
		syncJob := &syncAddClickhouseDataJob{
			secretsStore: h.secretsStore,
			runtimes:     h.runtimes,
			payload:      payload,
		}

		namedJobs = append(namedJobs, NamedJob{Name: "sync_clickhouse_replica_data", Job: syncJob})
	} else {
		verifyShardJob := &verifyClickhouseShardJob{runtimes: h.runtimes, payload: payload}

		namedJobs = append(namedJobs, NamedJob{Name: "verify_clickhouse_shard", Job: verifyShardJob})
	}

	namedJobs = append(namedJobs, NamedJob{
		Name: "sync_new_clickhouse_addresses",
		Job: &syncAddressesJob{
			addressBook: h.addressBook,
			root:        staticRootService(addClickhouseNewServiceName(payload.GetRequest())),
		},
	})

	targetBare, targetServiceName, targetErr := targetClickhouseNames(payload.GetRequest())
	if targetErr == nil && targetBare != "" {
		targetAddrJob := &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(targetServiceName)}

		namedJobs = append(namedJobs, NamedJob{Name: "sync_target_clickhouse_addresses", Job: targetAddrJob})
	}

	return namedJobs
}

func addClickhouseRole(r *velez_api.AddClickhouseNode_Request) string {
	role := strings.ToLower(strings.TrimSpace(r.GetRole()))
	if role == "" {
		return domain.ClickhouseRoleReplica
	}

	return role
}

func addClickhouseNewServiceName(r *velez_api.AddClickhouseNode_Request) string {
	_, full, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return labels.ClickhouseNamePrefix + r.GetName()
	}

	return full
}

func targetClickhouseNames(r *velez_api.AddClickhouseNode_Request) (string, string, error) {
	if strings.TrimSpace(r.GetTargetName()) == "" {
		return "", "", nil
	}

	bare, full, err := domain.NormalizeClickhouseName(r.GetTargetName())
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	return bare, full, nil
}

type resolveAddClickhouseGroupJob struct {
	runtimes     container_runtime.RuntimeResolver
	vervServices service.VervServicesService
	payload      *velez_api.AddClickhouseNodeTaskPayload
}

func (j *resolveAddClickhouseGroupJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	role := addClickhouseRole(r)
	if role != domain.ClickhouseRoleReplica && role != domain.ClickhouseRoleShard {
		return rerrors.Wrap(user_errors.ErrClickhouseRoleInvalid)
	}

	newBare, newServiceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	targetBare, targetServiceName, err := targetClickhouseNames(r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if targetBare != "" && targetServiceName == newServiceName {
		return rerrors.Wrap(user_errors.ErrClickhouseSameNode)
	}

	if targetBare == "" && strings.TrimSpace(r.GetSourceHttpUrl()) == "" {
		return rerrors.Wrap(user_errors.ErrClickhouseTargetRequired)
	}

	if r.GetSourceHttpUrl() != "" {
		err = clickhouse.ValidateSourceHTTPURL(r.GetSourceHttpUrl())
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	env := j.resolveEnvironment(ctx, targetServiceName)

	j.payload.Environment = env

	rt, err := j.runtimes.Runtime(ctx, env)
	if err != nil {
		return rerrors.Wrap(err, "resolve runtime for add clickhouse node")
	}

	group, existing, err := j.resolveGroupAndMembers(ctx, rt, targetServiceName, newBare)
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.Group = group
	existing = excludeClickhouseService(existing, newServiceName)

	if len(existing) == 0 {
		return rerrors.Wrap(user_errors.ErrClickhouseRemoteMemberUnreachable, "no existing local keeper members in group")
	}

	if j.payload.GetShard() == 0 {
		j.payload.Shard = computeAddClickhouseShard(role, targetServiceName, existing)
	}

	if j.payload.GetKeeperServerId() == 0 {
		j.payload.KeeperServerId = maxClickhouseKeeperId(existing) + 1
	}

	return nil
}

func (j *resolveAddClickhouseGroupJob) resolveEnvironment(ctx context.Context, targetServiceName string) string {
	env := j.payload.GetEnvironment()
	if env == "" {
		env = j.payload.GetRequest().GetEnvironment()
	}

	if targetServiceName != "" && env == "" {
		svc, err := j.vervServices.Get(ctx, domain.GetServiceReq{Name: targetServiceName})
		if err == nil {
			env = svc.Env
		}
	}

	return clickhouseEnvironmentOrDefault(env)
}

func (j *resolveAddClickhouseGroupJob) resolveGroupAndMembers(
	ctx context.Context, rt container_runtime.ContainerRuntime, targetServiceName, newBare string,
) (string, []container.Summary, error) {
	group := j.payload.GetGroup()

	if targetServiceName != "" {
		targetSummary, err := findLocalClickhouseContainer(ctx, rt, j.payload.GetEnvironment(), targetServiceName)
		if err == nil {
			if group == "" {
				group = domain.ClickhouseGroupFromLabels(targetSummary.Labels)
			}
		} else if strings.TrimSpace(j.payload.GetRequest().GetSourceHttpUrl()) == "" {
			return "", nil, rerrors.Wrap(err, "find target clickhouse node in local runtime")
		}
	}

	if group == "" {
		group = newBare
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), group)
	if err != nil {
		return "", nil, rerrors.Wrap(err)
	}

	return group, existing, nil
}

func computeAddClickhouseShard(role, targetServiceName string, existing []container.Summary) uint32 {
	if role == domain.ClickhouseRoleShard {
		maxShard := uint32(0)

		for _, summary := range existing {
			shard := domain.ClickhouseShardFromLabels(summary.Labels)
			if shard > maxShard {
				maxShard = shard
			}
		}

		return maxShard + 1
	}

	for _, summary := range existing {
		if summary.Labels[labels.VervServiceLabel] == targetServiceName {
			return domain.ClickhouseShardFromLabels(summary.Labels)
		}
	}

	if len(existing) > 0 {
		return domain.ClickhouseShardFromLabels(existing[0].Labels)
	}

	return domain.ClickhouseDefaultShard
}

func maxClickhouseKeeperId(existing []container.Summary) uint32 {
	maxId := uint32(0)

	for _, summary := range existing {
		id := domain.ClickhouseKeeperIdFromLabels(summary.Labels)
		if id > maxId {
			maxId = id
		}
	}

	return maxId
}

func excludeClickhouseService(summaries []container.Summary, serviceName string) []container.Summary {
	out := make([]container.Summary, 0, len(summaries))
	for _, summary := range summaries {
		if summary.Labels[labels.VervServiceLabel] != serviceName {
			out = append(out, summary)
		}
	}

	return out
}

type ensureAddClickhouseSecretJob struct {
	secretsStore secrets.Store
	runtimes     container_runtime.RuntimeResolver
	payload      *velez_api.AddClickhouseNodeTaskPayload
}

func (j *ensureAddClickhouseSecretJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	newBare, _, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, targetServiceName, err := targetClickhouseNames(r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "resolve runtime for clickhouse secret")
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing = excludeClickhouseService(existing, addClickhouseNewServiceName(r))
	if len(existing) == 0 {
		return rerrors.Wrap(user_errors.ErrClickhouseRemoteMemberUnreachable)
	}

	adminUser := clickhouseAdminUserFromEnvValue(r.GetSourceAdminUsername())
	if strings.TrimSpace(r.GetSourceAdminUsername()) == "" {
		adminUser, err = groupAdminUserFromSummaries(ctx, rt, existing)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	password, err := j.resolveGroupPassword(ctx, targetServiceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	verifyClient, err := j.sourceVerifyClient(rt, targetServiceName, existing, adminUser, password)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = verifyClient.Ping(ctx)
	if err != nil {
		return rerrors.Wrap(user_errors.ErrClickhouseCredentialsInvalid, "verify source clickhouse admin password")
	}

	err = j.secretsStore.Put(ctx, domain.ClickhouseAdminPasswordSecretRef(newBare), password)
	if err != nil {
		return rerrors.Wrap(err, "store new clickhouse node admin password")
	}

	if j.payload.GetPendingSecretOwner() != "" {
		delErr := j.secretsStore.Delete(ctx, domain.ClickhouseSourcePasswordSecretRef(j.payload.GetPendingSecretOwner()))
		if delErr != nil && !rerrors.Is(delErr, user_errors.ErrSecretNotFound) {
			log.Ctx(ctx).Warn().Err(delErr).Msg("error deleting pending clickhouse source password")
		}
	}

	return nil
}

func (j *ensureAddClickhouseSecretJob) resolveGroupPassword(
	ctx context.Context, targetServiceName string,
) (string, error) {
	if j.payload.GetPendingSecretOwner() != "" {
		pending, err := j.secretsStore.Get(ctx, domain.ClickhouseSourcePasswordSecretRef(j.payload.GetPendingSecretOwner()))
		if err == nil && pending != "" {
			return pending, nil
		}
	}

	targetBare := strings.TrimPrefix(targetServiceName, labels.ClickhouseNamePrefix)
	if targetBare != "" {
		stored, err := j.secretsStore.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(targetBare))
		if err == nil && stored != "" {
			return stored, nil
		}

		groupRef := domain.ClickhouseAdminPasswordSecretRef(j.payload.GetGroup())
		storedByGroup, groupErr := j.secretsStore.Get(ctx, groupRef)

		if groupErr == nil && storedByGroup != "" {
			return storedByGroup, nil
		}
	}

	return "", rerrors.Wrap(user_errors.ErrClickhouseCredentialsRequired)
}

func (j *ensureAddClickhouseSecretJob) sourceVerifyClient(
	rt container_runtime.ContainerRuntime, targetServiceName string,
	existing []container.Summary, user, password string,
) (*clickhouse.Client, error) {
	r := j.payload.GetRequest()
	if r.GetSourceHttpUrl() != "" {
		err := clickhouse.ValidateSourceHTTPURL(r.GetSourceHttpUrl())
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		return clickhouse.NewHTTPClient(r.GetSourceHttpUrl(), user, password), nil
	}

	for _, summary := range existing {
		if summary.Labels[labels.VervServiceLabel] == targetServiceName && summary.State == clickhouseRunningState {
			return clickhouse.NewExecClient(rt, summary.ID, user, password), nil
		}
	}

	for _, summary := range existing {
		if summary.State == clickhouseRunningState {
			return clickhouse.NewExecClient(rt, summary.ID, user, password), nil
		}
	}

	return nil, rerrors.Wrap(
		user_errors.ErrClickhouseInstanceNotFound, "no running local clickhouse member to verify against",
	)
}

func clickhouseAdminUserFromEnvValue(value string) string {
	user := strings.TrimSpace(value)
	if user == "" {
		return clickhouseAdminUserDefault
	}

	return user
}

func groupAdminUserFromSummaries(
	ctx context.Context, rt container_runtime.ContainerRuntime, summaries []container.Summary,
) (string, error) {
	for _, summary := range summaries {
		envMap, err := clickhouseContainerEnv(ctx, rt, summary)
		if err != nil {
			continue
		}

		user := strings.TrimSpace(envMap[domain.ClickhouseEnvUser])
		if user != "" {
			return user, nil
		}
	}

	return clickhouseAdminUserDefault, nil
}

type resolveAddClickhousePortsJob struct {
	ports   deployPortHolds
	payload *velez_api.AddClickhouseNodeTaskPayload
}

func (j *resolveAddClickhousePortsJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	reservation := newPortReservation(
		j.payload.GetEnvironment(), addClickhouseNewServiceName(r), j.payload.GetPortReservationId(),
	)

	if r.GetIsPortPublished() && j.payload.ExposedPort == nil {
		port, err := j.ports.hold(ctx, reservation, r.GetPort())
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.ExposedPort = &port
	}

	if r.GetReachableHost() == "" {
		return nil
	}

	err := j.holdPeerPorts(ctx, reservation)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *resolveAddClickhousePortsJob) Rollback(_ context.Context) error {
	reservation := newPortReservation(
		j.payload.GetEnvironment(), addClickhouseNewServiceName(j.payload.GetRequest()), j.payload.GetPortReservationId(),
	)

	releasePorts := []uint32{
		j.payload.GetExposedPort(), j.payload.GetNativeExposedPort(),
		j.payload.GetInterserverExposedPort(), j.payload.GetRaftExposedPort(),
	}
	j.ports.release(reservation, releasePorts...)

	return nil
}

func (j *resolveAddClickhousePortsJob) holdPeerPorts(ctx context.Context, reservation ports.Reservation) error {
	r := j.payload.GetRequest()

	if j.payload.GetNativeExposedPort() == 0 {
		port, err := j.ports.hold(ctx, reservation, r.GetNativePort())
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.NativeExposedPort = port
	}

	if j.payload.GetInterserverExposedPort() == 0 {
		port, err := j.ports.hold(ctx, reservation, r.GetInterserverPort())
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.InterserverExposedPort = port
	}

	if j.payload.GetRaftExposedPort() == 0 {
		port, err := j.ports.hold(ctx, reservation, r.GetRaftPort())
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.RaftExposedPort = port
	}

	return nil
}

func addClickhouseNewMember(p *velez_api.AddClickhouseNodeTaskPayload) clickhouse.Member {
	r := p.GetRequest()
	newServiceName := addClickhouseNewServiceName(r)
	shard := p.GetShard()

	if shard == 0 {
		shard = domain.ClickhouseDefaultShard
	}

	keeperId := p.GetKeeperServerId()
	if keeperId == 0 {
		keeperId = domain.ClickhouseDefaultKeeperId
	}

	reachable := strings.TrimSpace(r.GetReachableHost())
	if reachable == "" {
		raftHost := strings.TrimSpace(r.GetRaftReachableHost())

		return clickhouseMemberForEndpoints(
			keeperId, shard, newServiceName, newServiceName,
			uint16(domain.ClickhouseNativePort), uint16(domain.ClickhouseInterserverPort),
			uint16(domain.ClickhouseKeeperClientPort), uint16(domain.ClickhouseRaftPort), raftHost,
		)
	}

	raftHost := strings.TrimSpace(r.GetRaftReachableHost())
	if raftHost == "" {
		raftHost = reachable
	}

	return clickhouseMemberForEndpoints(
		keeperId, shard, newServiceName, reachable,
		uint16(p.GetNativeExposedPort()), uint16(p.GetInterserverExposedPort()),
		uint16(domain.ClickhouseKeeperClientPort), uint16(p.GetRaftExposedPort()), raftHost,
	)
}

func addClickhouseGroupPassword(
	ctx context.Context, store secrets.Store, r *velez_api.AddClickhouseNode_Request,
) (string, error) {
	bare, _, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	password, err := store.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		return "", rerrors.Wrap(err, "read stored clickhouse node password")
	}

	return password, nil
}

type updateGroupClickhouseConfigJob struct {
	secretsStore secrets.Store
	runtimes     container_runtime.RuntimeResolver
	payload      *velez_api.AddClickhouseNodeTaskPayload
}

func (j *updateGroupClickhouseConfigJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	_, newServiceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "resolve runtime for group config update")
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing = excludeClickhouseService(existing, newServiceName)
	if len(existing) == 0 {
		return rerrors.Wrap(user_errors.ErrClickhouseRemoteMemberUnreachable)
	}

	adminUser, err := groupAdminUserFromSummaries(ctx, rt, existing)
	if err != nil {
		return rerrors.Wrap(err)
	}

	password, err := addClickhouseGroupPassword(ctx, j.secretsStore, r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	newMember := addClickhouseNewMember(j.payload)
	allMembers := mergeClickhouseMembers(membersFromSummaries(existing), newMember)

	for _, summary := range existing {
		if summary.State != clickhouseRunningState {
			return rerrors.Wrap(
				user_errors.ErrClickhouseRemoteMemberUnreachable, "existing group member container is not running",
			)
		}

		selfMember := clickhouseMemberFromSummary(summary)

		xmlData, renderErr := clickhouse.RenderConfig(selfMember, allMembers, adminUser, password)
		if renderErr != nil {
			return rerrors.Wrap(renderErr)
		}

		applyErr := applyClickhouseConfigLive(ctx, rt, summary.ID, adminUser, password, xmlData)
		if applyErr != nil {
			return rerrors.Wrap(applyErr, "update velez.xml on existing group member")
		}
	}

	return nil
}

type deployAddClickhouseNodeJob struct {
	boxes          vervonomicon.BoxLookup
	secretsStore   secrets.Store
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	jobsEngine     Engine
	runtimes       container_runtime.RuntimeResolver
	payload        *velez_api.AddClickhouseNodeTaskPayload
}

func (j *deployAddClickhouseNodeJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	newBare, newServiceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "resolve runtime for add clickhouse deploy")
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing = excludeClickhouseService(existing, newServiceName)
	if len(existing) == 0 {
		return rerrors.Wrap(user_errors.ErrClickhouseRemoteMemberUnreachable)
	}

	adminUser, err := groupAdminUserFromSummaries(ctx, rt, existing)
	if err != nil {
		return rerrors.Wrap(err)
	}

	password, err := addClickhouseGroupPassword(ctx, j.secretsStore, r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	newMember := addClickhouseNewMember(j.payload)
	members := mergeClickhouseMembers(membersFromSummaries(existing), newMember)

	hostPorts := map[int]uint32{}
	if r.GetIsPortPublished() && j.payload.ExposedPort != nil {
		hostPorts[int(domain.ClickhouseHTTPPort)] = j.payload.GetExposedPort()
	}

	if r.GetReachableHost() != "" {
		addPublishedPeerHostPorts(hostPorts, j.payload)
	}

	containerLabels := domain.ClickhouseLabels(
		newServiceName, j.payload.GetGroup(), j.payload.GetShard(), j.payload.GetKeeperServerId(),
		newServiceName, strings.TrimSpace(r.GetReachableHost()),
	)

	params := clickhouseDeployParams{
		boxes:             j.boxes,
		configResolver:    j.configResolver,
		vervServices:      j.vervServices,
		engine:            j.jobsEngine,
		baseline:          addClickhouseBaselineAccessor{payload: j.payload},
		environment:       j.payload.GetEnvironment(),
		serviceName:       newServiceName,
		displayName:       newBare,
		box:               r.GetBox(),
		adminUser:         adminUser,
		password:          password,
		containerLabels:   containerLabels,
		self:              newMember,
		members:           members,
		hostPorts:         hostPorts,
		portReservationId: j.payload.GetPortReservationId(),
	}

	err = runClickhouseDeploy(ctx, params)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *deployAddClickhouseNodeJob) Rollback(ctx context.Context) error {
	_, newServiceName, err := domain.NormalizeClickhouseName(j.payload.GetRequest().GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	cleanupNewClickhouseNode(ctx, j.vervServices, j.runtimes, j.secretsStore, j.payload.GetEnvironment(), newServiceName)

	return nil
}

func addPublishedPeerHostPorts(hostPorts map[int]uint32, p *velez_api.AddClickhouseNodeTaskPayload) {
	if p.GetNativeExposedPort() != 0 {
		hostPorts[int(domain.ClickhouseNativePort)] = p.GetNativeExposedPort()
	}

	if p.GetInterserverExposedPort() != 0 {
		hostPorts[int(domain.ClickhouseInterserverPort)] = p.GetInterserverExposedPort()
	}

	if p.GetRaftExposedPort() != 0 {
		hostPorts[int(domain.ClickhouseRaftPort)] = p.GetRaftExposedPort()
	}
}

func cleanupNewClickhouseNode(
	ctx context.Context,
	services service.VervServicesService,
	runtimes container_runtime.RuntimeResolver,
	store secrets.Store,
	environment, serviceName string,
) {
	removeReq := domain.RemoveServiceReq{Name: serviceName, DropRunningInstances: true}

	err := services.Remove(ctx, removeReq)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("service", serviceName).Msg("best-effort remove of new clickhouse node failed")
	}

	rt, rtErr := runtimes.Runtime(ctx, environment)
	if rtErr == nil {
		volErr := rt.RemoveVolume(ctx, domain.ClickhouseDataVolumeNameFor(serviceName))
		if volErr != nil {
			log.Ctx(ctx).Warn().Err(volErr).Str("volume", domain.ClickhouseDataVolumeNameFor(serviceName)).
				Msg("best-effort remove of new clickhouse volume failed")
		}
	}

	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)
	secErr := store.Delete(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))

	if secErr != nil && !rerrors.Is(secErr, user_errors.ErrSecretNotFound) {
		log.Ctx(ctx).Warn().Err(secErr).Msg("best-effort delete of rolled-back clickhouse secret failed")
	}
}

type waitAddClickhouseDeployJob struct {
	jobsEngine Engine
	payload    *velez_api.AddClickhouseNodeTaskPayload
}

func (j *waitAddClickhouseDeployJob) Do(ctx context.Context) error {
	newServiceName := addClickhouseNewServiceName(j.payload.GetRequest())

	err := waitForSmerdDeployAfter(
		ctx, j.jobsEngine, j.payload.GetEnvironment(), newServiceName, j.payload.GetDeployBaselineTaskId(),
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type joinClickhouseKeeperJob struct {
	runtimes     container_runtime.RuntimeResolver
	secretsStore secrets.Store
	payload      *velez_api.AddClickhouseNodeTaskPayload
}

func (j *joinClickhouseKeeperJob) Do(ctx context.Context) error {
	joinCtx, cancel := context.WithTimeout(ctx, clickhouseKeeperJoinTimeout)
	defer cancel()

	ticker := time.NewTicker(clickhousePollInterval)
	defer ticker.Stop()

	for {
		readyErr := j.newNodeClickhouseReady(joinCtx)
		if readyErr == nil {
			addErr := j.tryReconfigAdd(joinCtx)
			if addErr == nil {
				return nil
			}

			readyErr = addErr
		}

		select {
		case <-joinCtx.Done():
			return rerrors.Wrap(readyErr, "timed out adding node to clickhouse keeper raft")
		case <-ticker.C:
		}
	}
}

func (j *joinClickhouseKeeperJob) newNodeClickhouseReady(ctx context.Context) error {
	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	newServiceName := addClickhouseNewServiceName(j.payload.GetRequest())

	summary, err := findLocalClickhouseContainer(ctx, rt, j.payload.GetEnvironment(), newServiceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	password, err := addClickhouseGroupPassword(ctx, j.secretsStore, j.payload.GetRequest())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	adminUser, err := groupAdminUserFromSummaries(ctx, rt, excludeClickhouseService(existing, newServiceName))
	if err != nil {
		return rerrors.Wrap(err)
	}

	client := clickhouse.NewExecClient(rt, summary.ID, adminUser, password)

	err = client.Ping(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *joinClickhouseKeeperJob) tryReconfigAdd(ctx context.Context) error {
	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	newServiceName := addClickhouseNewServiceName(j.payload.GetRequest())

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing = excludeClickhouseService(existing, newServiceName)

	adminUser, err := addClickhouseAdminUser(ctx, rt, existing, j.payload.GetRequest())
	if err != nil {
		return rerrors.Wrap(err)
	}

	password, err := addClickhouseGroupPassword(ctx, j.secretsStore, j.payload.GetRequest())
	if err != nil {
		return rerrors.Wrap(err)
	}

	leader, err := findKeeperLeaderClient(ctx, rt, existing, adminUser, password)
	if err != nil {
		return rerrors.Wrap(err)
	}

	newMember := addClickhouseNewMember(j.payload)

	err = leader.KeeperReconfigAdd(ctx, j.payload.GetKeeperServerId(), newMember.RaftHost, uint32(newMember.RaftPort))
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func isClickhouseKeeperJoinedMode(mode string) bool {
	return strings.EqualFold(mode, clickhouseKeeperModeFollower) || strings.EqualFold(mode, clickhouseKeeperModeLeader)
}

func addClickhouseAdminUser(
	ctx context.Context, rt container_runtime.ContainerRuntime,
	existing []container.Summary, r *velez_api.AddClickhouseNode_Request,
) (string, error) {
	if strings.TrimSpace(r.GetSourceAdminUsername()) != "" {
		return clickhouseAdminUserFromEnvValue(r.GetSourceAdminUsername()), nil
	}

	return groupAdminUserFromSummaries(ctx, rt, existing)
}

type waitAddClickhouseReadyJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store
	payload  *velez_api.AddClickhouseNodeTaskPayload
}

func (j *waitAddClickhouseReadyJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	_, newServiceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing = excludeClickhouseService(existing, newServiceName)

	adminUser, err := addClickhouseAdminUser(ctx, rt, existing, r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	bare := strings.TrimPrefix(newServiceName, labels.ClickhouseNamePrefix)

	password, err := j.secrets.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		return rerrors.Wrap(err, "read new clickhouse node password")
	}

	err = waitLocalClickhouseServiceReady(
		ctx, rt, j.payload.GetEnvironment(), newServiceName, adminUser, password, clickhouseHealthTimeout,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return waitClickhouseNewNodeRaftMode(ctx, rt, j.payload.GetEnvironment(), newServiceName, adminUser, password)
}

func waitClickhouseNewNodeRaftMode(
	ctx context.Context, rt container_runtime.ContainerRuntime, env, serviceName, user, password string,
) error {
	waitCtx, cancel := context.WithTimeout(ctx, clickhouseHealthTimeout)
	defer cancel()

	ticker := time.NewTicker(clickhousePollInterval)
	defer ticker.Stop()

	for {
		summary, err := findLocalClickhouseContainer(waitCtx, rt, env, serviceName)
		if err == nil && summary.State == clickhouseRunningState {
			client := clickhouse.NewExecClient(rt, summary.ID, user, password)
			mode, modeErr := client.KeeperMode(waitCtx)

			if modeErr == nil && isClickhouseKeeperJoinedMode(mode) {
				return nil
			}
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrClickhouseKeeperUnavailable, "new node keeper did not join raft")
		case <-ticker.C:
		}
	}
}

type syncAddClickhouseDataJob struct {
	secretsStore secrets.Store
	runtimes     container_runtime.RuntimeResolver
	payload      *velez_api.AddClickhouseNodeTaskPayload
}

func (j *syncAddClickhouseDataJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	_, newServiceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing, err := listLocalGroupContainers(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	if err != nil {
		return rerrors.Wrap(err)
	}

	existing = excludeClickhouseService(existing, newServiceName)

	adminUser, err := addClickhouseAdminUser(ctx, rt, existing, r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	password, err := addClickhouseGroupPassword(ctx, j.secretsStore, r)
	if err != nil {
		return rerrors.Wrap(err)
	}

	sourceClient, err := j.sourceClient(rt, existing, adminUser, password)
	if err != nil {
		return rerrors.Wrap(err)
	}

	targetSummary, err := findLocalClickhouseContainer(ctx, rt, j.payload.GetEnvironment(), newServiceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	targetClient := clickhouse.NewExecClient(rt, targetSummary.ID, adminUser, password)

	err = syncReplicaDatabases(ctx, sourceClient, targetClient, clickhouseDDLTimeout)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *syncAddClickhouseDataJob) sourceClient(
	rt container_runtime.ContainerRuntime, existing []container.Summary, adminUser, password string,
) (*clickhouse.Client, error) {
	r := j.payload.GetRequest()
	if r.GetSourceHttpUrl() != "" {
		err := clickhouse.ValidateSourceHTTPURL(r.GetSourceHttpUrl())
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		return clickhouse.NewHTTPClient(r.GetSourceHttpUrl(), adminUser, password), nil
	}

	_, targetServiceName, err := targetClickhouseNames(r)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	for _, summary := range existing {
		if summary.Labels[labels.VervServiceLabel] == targetServiceName && summary.State == clickhouseRunningState {
			return clickhouse.NewExecClient(rt, summary.ID, adminUser, password), nil
		}
	}

	for _, summary := range existing {
		shard := domain.ClickhouseShardFromLabels(summary.Labels)
		if summary.State == clickhouseRunningState && shard == j.payload.GetShard() {
			return clickhouse.NewExecClient(rt, summary.ID, adminUser, password), nil
		}
	}

	return nil, rerrors.Wrap(user_errors.ErrClickhouseInstanceNotFound, "no running same-shard source member for catch-up")
}

type verifyClickhouseShardJob struct {
	secretsStore secrets.Store
	runtimes     container_runtime.RuntimeResolver
	payload      *velez_api.AddClickhouseNodeTaskPayload
}

func (j *verifyClickhouseShardJob) Do(ctx context.Context) error {
	_, newServiceName, err := domain.NormalizeClickhouseName(j.payload.GetRequest().GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	rt, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	groupMembers := mustListClickhouseGroup(ctx, rt, j.payload.GetEnvironment(), j.payload.GetGroup())
	existing := excludeClickhouseService(groupMembers, newServiceName)

	adminUser, err := addClickhouseAdminUser(ctx, rt, existing, j.payload.GetRequest())
	if err != nil {
		return rerrors.Wrap(err)
	}

	password, err := addClickhouseGroupPassword(ctx, j.secretsStore, j.payload.GetRequest())
	if err != nil {
		return rerrors.Wrap(err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, clickhouseHealthTimeout)
	defer cancel()

	ticker := time.NewTicker(clickhousePollInterval)
	defer ticker.Stop()

	for {
		shardFound := false
		summary, findErr := findLocalClickhouseContainer(waitCtx, rt, j.payload.GetEnvironment(), newServiceName)

		if findErr == nil && summary.State == clickhouseRunningState {
			client := clickhouse.NewExecClient(rt, summary.ID, adminUser, password)

			rows, queryErr := client.Query(waitCtx, "SELECT DISTINCT shard_num FROM system.clusters WHERE cluster = 'default'")
			if queryErr == nil {
				for _, row := range rows {
					if uint32(clickhouse.Uint64Value(row, "shard_num")) == j.payload.GetShard() {
						shardFound = true

						break
					}
				}
			}
		}

		if shardFound {
			return nil
		}

		select {
		case <-waitCtx.Done():
			return rerrors.Wrap(user_errors.ErrClickhouseQueryFailed, "new shard missing in system.clusters on new node")
		case <-ticker.C:
		}
	}
}

func mustListClickhouseGroup(
	ctx context.Context, rt container_runtime.ContainerRuntime, env, group string,
) []container.Summary {
	existing, err := listLocalGroupContainers(ctx, rt, env, group)
	if err != nil {
		return nil
	}

	return existing
}
