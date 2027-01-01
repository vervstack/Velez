package jobs

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/clickhouse"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
)

type createClickhouseInstanceHandler struct {
	nodeClients    node_clients.NodeClients
	dataStorage    storage.Storage
	secretsStore   secrets.Store
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	jobsEngine     Engine
	runtimes       container_runtime.RuntimeResolver
	addressBook    service.AddressBook
}

func NewCreateClickhouseInstanceHandler(
	nodeClients node_clients.NodeClients,
	dataStorage storage.Storage,
	secretsStore secrets.Store,
	vervServices service.VervServicesService,
	configResolver service.ServiceConfigResolver,
	jobsEngine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &createClickhouseInstanceHandler{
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

func (h *createClickhouseInstanceHandler) Action() string {
	return CreateClickhouseInstanceAction
}

func (h *createClickhouseInstanceHandler) NewContext() TaskContext {
	return &velez_api.CreateClickhouseInstanceTaskPayload{}
}

func (h *createClickhouseInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.CreateClickhouseInstanceTaskPayload)
	if !ok {
		panic("create_clickhouse_instance: BuildJobs called with mismatched TaskContext type")
	}

	namedJobs := []NamedJob{
		{
			Name: "ensure_clickhouse_secret",
			Job:  &ensureClickhouseSecretJob{store: h.secretsStore, payload: payload},
		},
		{
			Name: "resolve_clickhouse_ports",
			Job: &resolveClickhousePortsJob{
				ports:   deployPortHolds{manager: h.nodeClients.PortManager()},
				payload: payload,
			},
		},
		{
			Name: "deploy_clickhouse",
			Job: &deployClickhouseInstanceJob{
				boxes:          h.dataStorage.ResourceBoxes(),
				configResolver: h.configResolver,
				vervServices:   h.vervServices,
				secretsStore:   h.secretsStore,
				jobsEngine:     h.jobsEngine,
				payload:        payload,
			},
		},
		{
			Name: "wait_clickhouse_deploy",
			Job: &waitClickhouseDeployJob{
				jobsEngine: h.jobsEngine,
				runtimes:   h.runtimes,
				secrets:    h.secretsStore,
				payload:    payload,
			},
		},
	}

	if strings.TrimSpace(payload.GetRequest().GetOwnerService()) != "" {
		ownerJob := &bindClickhouseOwnerJob{storage: h.dataStorage, payload: payload}

		namedJobs = append(namedJobs, NamedJob{Name: "bind_clickhouse_owner", Job: ownerJob})
	}

	namedJobs = append(namedJobs, NamedJob{
		Name: stepSyncAddresses,
		Job: &syncAddressesJob{
			addressBook: h.addressBook,
			root:        staticRootService(labelsClickhouseServiceName(payload.GetRequest().GetName())),
		},
	})

	return namedJobs
}

func labelsClickhouseServiceName(name string) string {
	return labels.ClickhouseNamePrefix + strings.TrimPrefix(name, labels.ClickhouseNamePrefix)
}

func generateClickhousePassword() (string, error) {
	return s3RandomBase64(clickhouseAdminPasswordBytes)
}

type ensureClickhouseSecretJob struct {
	store   secrets.Store
	payload *velez_api.CreateClickhouseInstanceTaskPayload
}

func (j *ensureClickhouseSecretJob) Do(ctx context.Context) error {
	_, _, err := domain.NormalizeClickhouseName(j.payload.GetRequest().GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	bare := strings.TrimPrefix(j.payload.GetRequest().GetName(), labels.ClickhouseNamePrefix)

	err = ensureSecret(ctx, j.store, domain.ClickhouseAdminPasswordSecretRef(bare), generateClickhousePassword)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type resolveClickhousePortsJob struct {
	ports   deployPortHolds
	payload *velez_api.CreateClickhouseInstanceTaskPayload
}

func (j *resolveClickhousePortsJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	if !r.GetIsPortPublished() || j.payload.ExposedPort != nil {
		return nil
	}

	reservation := newPortReservation(
		clickhouseEnvironmentOrDefault(r.GetEnvironment()),
		labelsClickhouseServiceName(r.GetName()),
		j.payload.GetPortReservationId(),
	)

	port, err := j.ports.hold(ctx, reservation, r.GetPort())
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.ExposedPort = &port

	return nil
}

func (j *resolveClickhousePortsJob) Rollback(_ context.Context) error {
	if j.payload.ExposedPort == nil {
		return nil
	}

	reservation := newPortReservation(
		clickhouseEnvironmentOrDefault(j.payload.GetRequest().GetEnvironment()),
		labelsClickhouseServiceName(j.payload.GetRequest().GetName()),
		j.payload.GetPortReservationId(),
	)
	j.ports.release(reservation, j.payload.GetExposedPort())

	return nil
}

type deployClickhouseInstanceJob struct {
	boxes          vervonomicon.BoxLookup
	configResolver service.ServiceConfigResolver
	vervServices   service.VervServicesService
	secretsStore   secrets.Store
	jobsEngine     Engine
	payload        *velez_api.CreateClickhouseInstanceTaskPayload
}

func (j *deployClickhouseInstanceJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	bare, serviceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	env := clickhouseEnvironmentOrDefault(r.GetEnvironment())

	adminUser := strings.TrimSpace(r.GetAdminUsername())
	if adminUser == "" {
		adminUser = clickhouseAdminUserDefault
	}

	password, err := j.secretsStore.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		return rerrors.Wrap(err, "read clickhouse admin password for deploy")
	}

	hostPorts := map[int]uint32{}
	if r.GetIsPortPublished() && j.payload.ExposedPort != nil {
		hostPorts[int(domain.ClickhouseHTTPPort)] = j.payload.GetExposedPort()
	}

	shard := domain.ClickhouseDefaultShard
	keeperId := domain.ClickhouseDefaultKeeperId
	member := clickhouseMemberForEndpoints(
		keeperId, shard, serviceName, serviceName,
		uint16(domain.ClickhouseNativePort), uint16(domain.ClickhouseInterserverPort),
		uint16(domain.ClickhouseKeeperClientPort), uint16(domain.ClickhouseRaftPort), serviceName,
	)

	containerLabels := domain.ClickhouseLabels(serviceName, bare, shard, keeperId, serviceName, "")

	params := clickhouseDeployParams{
		boxes:             j.boxes,
		configResolver:    j.configResolver,
		vervServices:      j.vervServices,
		engine:            j.jobsEngine,
		baseline:          createClickhouseBaselineAccessor{payload: j.payload},
		environment:       env,
		serviceName:       serviceName,
		displayName:       bare,
		box:               r.GetBox(),
		adminUser:         adminUser,
		password:          password,
		containerLabels:   containerLabels,
		self:              member,
		members:           []clickhouse.Member{member},
		hostPorts:         hostPorts,
		portReservationId: j.payload.GetPortReservationId(),
	}

	err = runClickhouseDeploy(ctx, params)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type waitClickhouseDeployJob struct {
	jobsEngine Engine
	runtimes   container_runtime.RuntimeResolver
	secrets    secrets.Store
	payload    *velez_api.CreateClickhouseInstanceTaskPayload
}

func (j *waitClickhouseDeployJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	_, serviceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	env := clickhouseEnvironmentOrDefault(r.GetEnvironment())

	err = waitForSmerdDeployAfter(ctx, j.jobsEngine, env, serviceName, j.payload.GetDeployBaselineTaskId())
	if err != nil {
		return rerrors.Wrap(err)
	}

	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)

	password, err := j.secrets.Get(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil {
		return rerrors.Wrap(err, "read clickhouse admin password for readiness")
	}

	adminUser := strings.TrimSpace(r.GetAdminUsername())
	if adminUser == "" {
		adminUser = clickhouseAdminUserDefault
	}

	rt, err := j.runtimes.Runtime(ctx, env)
	if err != nil {
		return rerrors.Wrap(err, "resolve runtime for clickhouse readiness")
	}

	err = waitLocalClickhouseServiceReady(ctx, rt, env, serviceName, adminUser, password, clickhouseHealthTimeout)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type bindClickhouseOwnerJob struct {
	storage storage.Storage
	payload *velez_api.CreateClickhouseInstanceTaskPayload
}

func (j *bindClickhouseOwnerJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	_, serviceName, err := domain.NormalizeClickhouseName(r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.storage.ServiceResources().UpsertResource(
		ctx, strings.TrimSpace(r.GetOwnerService()), serviceName, domain.ClickhouseDescriptorName,
	)
	if err != nil {
		return rerrors.Wrap(err, "bind clickhouse owner service")
	}

	return nil
}
