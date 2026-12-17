package jobs

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/couchdb"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	CreateCouchdbInstanceAction = "create_couchdb_instance"
	couchdbDescriptorName       = "couchdb"
	defaultCouchdbAdminUser     = "admin"
	resourceTypeCouchdb         = "couchdb"
	couchdbPasswordBytes        = 24
)

type createCouchdbInstanceHandler struct {
	nodes       node_clients.NodeClients
	storage     storage.Storage
	secrets     secrets.Store
	services    service.VervServicesService
	engine      Engine
	addressBook service.AddressBook
}

func NewCreateCouchdbInstanceHandler(
	nodes node_clients.NodeClients, storage storage.Storage, secrets secrets.Store,
	services service.VervServicesService, engine Engine, addressBook service.AddressBook,
) TaskHandler {
	return &createCouchdbInstanceHandler{
		nodes: nodes, storage: storage, secrets: secrets, services: services, engine: engine, addressBook: addressBook,
	}
}
func (h *createCouchdbInstanceHandler) Action() string { return CreateCouchdbInstanceAction }
func (h *createCouchdbInstanceHandler) NewContext() TaskContext {
	return &velez_api.CreateCouchdbInstanceTaskPayload{}
}
func (h *createCouchdbInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.CreateCouchdbInstanceTaskPayload)
	if !ok {
		panic("create_couchdb_instance: mismatched task context")
	}

	name := labels.CouchdbNamePrefix + p.GetRequest().GetName()
	jobs := []NamedJob{
		{Name: "ensure_couchdb_secret", Job: &ensureCouchdbSecretJob{store: h.secrets, payload: p}},
		{Name: "resolve_couchdb_ports", Job: &resolveCouchdbPortsJob{
			ports: deployPortHolds{manager: h.nodes.PortManager()}, payload: p,
		}},
		{Name: "deploy_couchdb", Job: &deployCouchdbJob{handler: h, payload: p}},
		{Name: "wait_couchdb_deploy", Job: &waitCouchdbJob{engine: h.engine, payload: p}},
		{Name: "upsert_couchdb_instance", Job: &upsertCouchdbJob{storage: h.storage, payload: p}},
	}

	if strings.TrimSpace(p.GetRequest().GetOwnerService()) != "" {
		jobs = append(jobs, NamedJob{Name: "bind_owner_service", Job: &bindCouchdbOwnerJob{storage: h.storage, payload: p}})
	}

	sync := &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(name)}

	return append(jobs, NamedJob{Name: stepSyncAddresses, Job: sync})
}

type ensureCouchdbSecretJob struct {
	store   secrets.Store
	payload *velez_api.CreateCouchdbInstanceTaskPayload
}

func (j *ensureCouchdbSecretJob) Do(ctx context.Context) error {
	err := ensureSecret(
		ctx, j.store, domain.CouchdbAdminPasswordSecretRef(j.payload.GetRequest().GetName()), generateCouchdbPassword,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
func generateCouchdbPassword() (string, error) { return s3RandomBase64(couchdbPasswordBytes) }

type resolveCouchdbPortsJob struct {
	ports   deployPortHolds
	payload *velez_api.CreateCouchdbInstanceTaskPayload
}

func (j *resolveCouchdbPortsJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	if r.IsPortPublished != nil && !r.GetIsPortPublished() {
		return nil
	}

	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	if j.payload.ExposedPort != nil {
		return nil
	}

	p, err := j.ports.hold(ctx, j.reservation(), r.GetPort())
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.ExposedPort = &p

	return nil
}
func (j *resolveCouchdbPortsJob) Rollback(_ context.Context) error {
	j.ports.release(j.reservation(), j.payload.GetExposedPort())

	return nil
}

func (j *resolveCouchdbPortsJob) reservation() ports.Reservation {
	r := j.payload.GetRequest()

	return newPortReservation(r.GetEnvironment(), labels.CouchdbNamePrefix+r.GetName(), j.payload.GetPortReservationId())
}

type deployCouchdbJob struct {
	handler *createCouchdbInstanceHandler
	payload *velez_api.CreateCouchdbInstanceTaskPayload
}

func (j *deployCouchdbJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()
	name := labels.CouchdbNamePrefix + r.GetName()
	hostPorts := map[int]uint32{couchdb.DefaultContainerPort: j.payload.GetExposedPort()}
	volumes := map[string]string{"couchdb-data": name + "_data"}

	descriptor, req, err := resolveS3Descriptor(
		ctx, j.handler.storage.ResourceBoxes(), couchdbDescriptorName, r.GetEnvironment(), r.GetBox(),
		hostPorts, volumes, nil,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	// The shared resolver removes unpublished ports only for Garage's API port.
	if r.IsPortPublished != nil && !r.GetIsPortPublished() {
		descriptor.Deployment.App.Ports = nil

		resolver := vervonomicon.NewBoxResolver(j.handler.storage.ResourceBoxes())

		req, err = resolver.ResolveRequest(ctx, descriptor, r.GetEnvironment(), "")
		if err != nil {
			return rerrors.Wrap(err)
		}

		vervonomicon.BindEnvironmentNetwork(req)
	}

	req.Name = name
	if req.Labels == nil {
		req.Labels = make(map[string]string)
	}

	req.Labels[labels.VervServiceLabel] = name
	req.Labels[labels.DisplayNameLabel] = r.GetName()
	req.Labels[labels.CouchdbInstanceLabel] = r.GetName()

	password, err := j.handler.secrets.Get(ctx, domain.CouchdbAdminPasswordSecretRef(r.GetName()))
	if err != nil {
		return rerrors.Wrap(err)
	}

	user := r.GetAdminUsername()
	if user == "" {
		user = defaultCouchdbAdminUser
	}

	env := map[string]string{"COUCHDB_USER": user, "COUCHDB_PASSWORD": password}
	setRequestEnv(req, env)

	deploy := domain.CreateDeployReq{
		ServiceName: name, DisplayName: r.GetName(), VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{CreateSmerd_Request: req, PortReservationId: j.payload.GetPortReservationId()},
	}

	err = recordDeployBaseline(ctx, j.handler.engine, j.payload, SmerdEntityID(r.GetEnvironment(), name))
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.handler.services.CreateNewDeploy(ctx, deploy)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type waitCouchdbJob struct {
	engine  Engine
	payload *velez_api.CreateCouchdbInstanceTaskPayload
}

func (j *waitCouchdbJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	err := waitForSmerdDeployAfter(
		ctx, j.engine, r.GetEnvironment(), labels.CouchdbNamePrefix+r.GetName(), j.payload.GetDeployBaselineTaskId(),
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type upsertCouchdbJob struct {
	storage storage.Storage
	payload *velez_api.CreateCouchdbInstanceTaskPayload
}

func (j *upsertCouchdbJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	svc, err := j.storage.Services().GetByName(ctx, labels.CouchdbNamePrefix+r.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	user := r.GetAdminUsername()
	if user == "" {
		user = defaultCouchdbAdminUser
	}

	row := domain.UpsertCouchdbInstanceReq{
		ServiceId: svc.ID, AdminUsername: user, SecretRef: domain.CouchdbAdminPasswordSecretRef(r.GetName()).String(),
		Port: couchdb.DefaultContainerPort,
	}

	_, err = j.storage.CouchdbInstances().UpsertCouchdbInstance(ctx, row)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type bindCouchdbOwnerJob struct {
	storage storage.Storage
	payload *velez_api.CreateCouchdbInstanceTaskPayload
}

func (j *bindCouchdbOwnerJob) Do(ctx context.Context) error {
	r := j.payload.GetRequest()

	err := j.storage.ServiceResources().UpsertResource(
		ctx, strings.TrimSpace(r.GetOwnerService()), labels.CouchdbNamePrefix+r.GetName(), resourceTypeCouchdb,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
