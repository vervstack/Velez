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
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	CreateRedisInstanceAction = "create_redis_instance"
	resourceTypeRedis         = domain.RedisResourceType
)

type createRedisInstanceHandler struct {
	nodeClients node_clients.NodeClients
	storage     storage.Storage
	secrets     secrets.Store
	services    service.VervServicesService
	engine      Engine
	runtimes    container_runtime.RuntimeResolver
	addressBook service.AddressBook
}

func NewCreateRedisInstanceHandler(
	nodeClients node_clients.NodeClients,
	store storage.Storage,
	secretsStore secrets.Store,
	services service.VervServicesService,
	engine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &createRedisInstanceHandler{
		nodeClients: nodeClients,
		storage:     store,
		secrets:     secretsStore,
		services:    services,
		engine:      engine,
		runtimes:    runtimes,
		addressBook: addressBook,
	}
}

func (h *createRedisInstanceHandler) Action() string { return CreateRedisInstanceAction }
func (h *createRedisInstanceHandler) NewContext() TaskContext {
	return &velez_api.CreateRedisInstanceTaskPayload{}
}

func (h *createRedisInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.CreateRedisInstanceTaskPayload)
	if !ok {
		panic("create_redis_instance: mismatched task context")
	}

	newBare, _ := domain.RedisBareName(p.GetRequest().GetName())
	serviceName := labels.RedisNamePrefix + newBare
	envName := p.GetRequest().GetEnvironment()

	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	result := []NamedJob{
		{Name: "ensure_redis_secret", Job: &ensureRedisSecretJob{store: h.secrets, owner: newBare}},
		{Name: "resolve_redis_ports", Job: &resolveRedisPortsJob{
			manager: h.nodeClients.PortManager(), payload: p, envName: envName,
		}},
		{Name: "deploy_redis", Job: &deployRedisJob{
			boxes: h.storage.ResourceBoxes(), secrets: h.secrets, services: h.services,
			engine: h.engine, payload: p, ownerBare: newBare, envName: envName,
		}},
		{Name: "wait_redis_deploy", Job: &waitRedisDeployJob{
			runtimes: h.runtimes, engine: h.engine, secrets: h.secrets,
			service: serviceName, envName: envName, ownerBare: newBare, payload: p,
		}},
	}

	ownerService := strings.TrimSpace(p.GetRequest().GetOwnerService())
	if ownerService != "" {
		bind := &bindRedisOwnerJob{storage: h.storage, ownerService: ownerService, resourceName: serviceName}

		result = append(result, NamedJob{Name: "bind_redis_owner", Job: bind})
	}

	sync := &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(serviceName)}

	return append(result, NamedJob{Name: stepSyncAddresses, Job: sync})
}

type ensureRedisSecretJob struct {
	store secrets.Store
	owner string
}

func (j *ensureRedisSecretJob) Do(ctx context.Context) error {
	err := ensureSecret(ctx, j.store, domain.RedisAdminPasswordSecretRef(j.owner), generateRedisPassword)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type resolveRedisPortsJob struct {
	manager ports.PortManager
	payload *velez_api.CreateRedisInstanceTaskPayload
	envName string
}

func (j *resolveRedisPortsJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	if !r.GetIsPortPublished() {
		return nil
	}

	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	if j.payload.ExposedPort != nil && j.payload.GetExposedPort() != 0 {
		return nil
	}

	holds := deployPortHolds{manager: j.manager}
	res := newPortReservation(j.envName, labels.RedisNamePrefix+r.GetName(), j.payload.GetPortReservationId())

	held, err := holds.hold(ctx, res, r.GetPort())
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.ExposedPort = &held

	return nil
}

func (j *resolveRedisPortsJob) Rollback(_ context.Context) error {
	if j.payload.GetExposedPort() == 0 || j.payload.GetPortReservationId() == "" {
		return nil
	}

	holds := deployPortHolds{manager: j.manager}
	serviceName := labels.RedisNamePrefix + j.payload.GetRequest().GetName()
	res := newPortReservation(j.envName, serviceName, j.payload.GetPortReservationId())
	holds.release(res, j.payload.GetExposedPort())

	return nil
}

type deployRedisJob struct {
	boxes     vervonomicon.BoxLookup
	secrets   secrets.Store
	services  service.VervServicesService
	engine    Engine
	payload   *velez_api.CreateRedisInstanceTaskPayload
	ownerBare string
	envName   string
}

func (j *deployRedisJob) Do(ctx context.Context) error {
	pw, err := j.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(j.ownerBare))
	if err != nil {
		return rerrors.Wrap(err, "error reading generated redis password")
	}

	r := j.payload.GetRequest()
	serviceName := labels.RedisNamePrefix + j.ownerBare
	publish := r.GetIsPortPublished()
	spec := redisDescriptorSpec{
		serviceName: serviceName,
		bareName:    j.ownerBare,
		group:       j.ownerBare,
		role:        domain.RedisRoleMaster,
		environment: j.envName,
		box:         r.GetBox(),
		password:    pw,
		command:     domain.RedisStandaloneShellCommand(),
		publish:     publish,
		hostPort:    j.payload.GetExposedPort(),
	}

	descriptor, req, err := resolveRedisDescriptor(ctx, j.boxes, spec)
	if err != nil {
		return rerrors.Wrap(err)
	}

	deploy := domain.CreateDeployReq{
		ServiceName:    serviceName,
		DisplayName:    j.ownerBare,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: req,
			PortReservationId:   j.payload.GetPortReservationId(),
		},
	}

	err = recordDeployBaseline(ctx, j.engine, j.payload, SmerdEntityID(j.envName, serviceName))
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.services.CreateNewDeploy(ctx, deploy)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *deployRedisJob) Rollback(ctx context.Context) error {
	serviceName := labels.RedisNamePrefix + j.ownerBare
	removeReq := domain.RemoveServiceReq{
		Name:                 serviceName,
		DropRunningInstances: true,
		Environment:          j.envName,
	}

	err := j.services.Remove(ctx, removeReq)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("service", serviceName).Msg("best-effort rollback of failed redis deploy")
	}

	return nil
}

type waitRedisDeployJob struct {
	runtimes  container_runtime.RuntimeResolver
	secrets   secrets.Store
	engine    Engine
	service   string
	envName   string
	ownerBare string
	payload   *velez_api.CreateRedisInstanceTaskPayload
}

func (j *waitRedisDeployJob) Do(ctx context.Context) error {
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

	pw, err := j.secrets.Get(ctx, domain.RedisAdminPasswordSecretRef(j.ownerBare))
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

	return nil
}

func waitForRedisRootContainer(
	ctx context.Context, rt container_runtime.ContainerRuntime, serviceName string,
) (container.Summary, error) {
	waitCtx, cancel := context.WithTimeout(ctx, redisPingTimeout)
	defer cancel()

	for {
		summary, found, err := findRedisRootSummary(waitCtx, rt, serviceName)
		if err != nil {
			return container.Summary{}, rerrors.Wrap(err)
		}

		if found {
			return summary, nil
		}

		select {
		case <-waitCtx.Done():
			return container.Summary{}, rerrors.Wrap(user_errors.ErrRedisNotReady)
		case <-time.After(redisSentinelPoll):
		}
	}
}

type bindRedisOwnerJob struct {
	storage      storage.Storage
	ownerService string
	resourceName string
}

func (j *bindRedisOwnerJob) Do(ctx context.Context) error {
	err := j.storage.ServiceResources().UpsertResource(
		ctx, j.ownerService, j.resourceName, resourceTypeRedis,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
