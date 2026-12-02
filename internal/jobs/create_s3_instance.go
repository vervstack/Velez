package jobs

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"
	"go.redsock.ru/toolbox"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/garage"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	CreateS3InstanceAction = "create_s3_instance"

	stepGenerateS3Secrets = "generate_secrets"
	stepDeployGarage      = "deploy_garage"
	stepWaitGarage        = "wait_garage"
	stepApplyGarageLayout = "apply_layout"
	stepDeployGarageWebUi = "deploy_web_ui"
	stepWaitGarageWebUi   = "wait_web_ui"

	s3GarageDescriptorName = "garage"
	s3WebUiDescriptorName  = "garage-webui"

	s3MetaDescriptorVolume = "garage-meta"
	s3DataDescriptorVolume = "garage-data"

	envGarageRpcSecret  = "GARAGE_RPC_SECRET"
	envGarageAdminToken = "GARAGE_ADMIN_TOKEN"

	envWebUiApiBaseUrl    = "API_BASE_URL"
	envWebUiS3EndpointUrl = "S3_ENDPOINT_URL"
	envWebUiS3Region      = "S3_REGION"
	envWebUiApiAdminKey   = "API_ADMIN_KEY"
	envWebUiAuthUserPass  = "AUTH_USER_PASS"

	s3RpcSecretByteCount     = 32
	s3AdminTokenByteCount    = 32
	s3WebUiPasswordByteCount = 12

	s3DeployWaitTimeout  = 180 * time.Second
	s3HealthWaitTimeout  = 60 * time.Second
	s3HealthPollInterval = time.Second

	s3LayoutZone                  = "dc1"
	s3LayoutNominalCapacity int64 = 1_000_000_000

	garageConfigTemplate = `metadata_dir = "%s"
data_dir = "%s"
db_engine = "sqlite"
replication_factor = 1
rpc_bind_addr = "[::]:%d"
rpc_public_addr = "%s:%d"

[s3_api]
s3_region = "%s"
api_bind_addr = "[::]:%d"

[admin]
api_bind_addr = "[::]:%d"
`
)

var errGarageNoNodes = rerrors.New("garage cluster status lists no nodes")

type createS3InstanceHandler struct {
	nodeClients    node_clients.NodeClients
	dataStorage    storage.Storage
	secretsStore   secrets.Store
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	jobsEngine     Engine
	runtimes       container_runtime.RuntimeResolver
	addressBook    service.AddressBook
}

func NewCreateS3InstanceHandler(
	nodeClients node_clients.NodeClients,
	dataStorage storage.Storage,
	secretsStore secrets.Store,
	vervServices service.VervServicesService,
	configResolver service.ServiceConfigResolver,
	jobsEngine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &createS3InstanceHandler{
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

func (h *createS3InstanceHandler) Action() string {
	return CreateS3InstanceAction
}

func (h *createS3InstanceHandler) NewContext() TaskContext {
	return &velez_api.CreateS3InstanceTaskPayload{}
}

func (h *createS3InstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.CreateS3InstanceTaskPayload)
	if !ok {
		panic("create_s3_instance: BuildJobs called with mismatched TaskContext type")
	}

	namedJobs := []NamedJob{
		{
			Name: stepGenerateS3Secrets,
			Job:  &generateS3SecretsJob{secrets: h.secretsStore, payload: payload},
		},
		{
			Name: stepResolvePorts,
			Job:  &resolveS3PortsJob{ports: deployPortHolds{manager: h.nodeClients.PortManager()}, payload: payload},
		},
		{
			Name: stepDeployGarage,
			Job: &deployGarageJob{
				boxes:          h.dataStorage.ResourceBoxes(),
				vervServices:   h.vervServices,
				configResolver: h.configResolver,
				jobsEngine:     h.jobsEngine,
				secrets:        h.secretsStore,
				payload:        payload,
			},
		},
		{
			Name: stepWaitGarage,
			Job: &waitGarageJob{
				jobsEngine:   h.jobsEngine,
				payload:      payload,
				vervServices: h.vervServices,
			},
		},
		{
			Name: stepApplyGarageLayout,
			Job: &applyGarageLayoutJob{
				runtimes: h.runtimes,
				secrets:  h.secretsStore,
				payload:  payload,
			},
		},
	}

	if payload.GetRequest().GetEnableWebUi() {
		deployWebUi := &deployGarageWebUiJob{
			boxes:    h.dataStorage.ResourceBoxes(),
			runtimes: h.runtimes,
			secrets:  h.secretsStore,
			payload:  payload,
		}

		waitWebUi := &waitGarageWebUiJob{runtimes: h.runtimes, payload: payload}

		namedJobs = append(namedJobs,
			NamedJob{Name: stepDeployGarageWebUi, Job: deployWebUi},
			NamedJob{Name: stepWaitGarageWebUi, Job: waitWebUi},
		)
	}

	syncJob := &syncAddressesJob{
		addressBook: h.addressBook,
		root:        staticRootService(domain.S3ServiceName(payload.GetRequest().GetName())),
	}

	namedJobs = append(namedJobs, NamedJob{Name: stepSyncAddresses, Job: syncJob})

	return namedJobs
}

func s3Region(request *velez_api.CreateS3Instance_Request) string {
	return toolbox.Coalesce(request.GetRegion(), domain.S3DefaultRegion)
}

func s3RandomHex(byteCount int) (string, error) {
	buf := make([]byte, byteCount)

	_, err := rand.Read(buf)
	if err != nil {
		return "", rerrors.Wrap(err, "error reading random bytes")
	}

	return hex.EncodeToString(buf), nil
}

func s3RandomBase64(byteCount int) (string, error) {
	buf := make([]byte, byteCount)

	_, err := rand.Read(buf)
	if err != nil {
		return "", rerrors.Wrap(err, "error reading random bytes")
	}

	return base64.StdEncoding.EncodeToString(buf), nil
}

// ensureSecret keeps a resumed task on the secret an earlier run already
// stored: a regenerated rpc secret or admin token would not match the
// container that was already deployed with the old one.
func ensureSecret(
	ctx context.Context,
	store secrets.Store,
	ref domain.SecretRef,
	generate func() (string, error),
) error {
	_, err := store.Get(ctx, ref)
	if err == nil {
		return nil
	}

	if !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err, "error reading secret")
	}

	value, err := generate()
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = store.Put(ctx, ref, value)
	if err != nil {
		return rerrors.Wrap(err, "error putting secret")
	}

	return nil
}

type generateS3SecretsJob struct {
	secrets secrets.Store
	payload *velez_api.CreateS3InstanceTaskPayload
}

func (j *generateS3SecretsJob) Do(ctx context.Context) error {
	name := j.payload.GetRequest().GetName()

	err := ensureSecret(ctx, j.secrets, domain.S3RpcSecretRef(name), generateS3RpcSecret)
	if err != nil {
		return rerrors.Wrap(err, "error ensuring rpc secret")
	}

	err = ensureSecret(ctx, j.secrets, domain.S3AdminTokenSecretRef(name), generateS3AdminToken)
	if err != nil {
		return rerrors.Wrap(err, "error ensuring admin token")
	}

	if !j.payload.GetRequest().GetEnableWebUi() {
		return nil
	}

	err = ensureSecret(ctx, j.secrets, domain.S3WebUiPasswordSecretRef(name), generateS3WebUiPassword)
	if err != nil {
		return rerrors.Wrap(err, "error ensuring web ui password")
	}

	return nil
}

func generateS3RpcSecret() (string, error) {
	return s3RandomHex(s3RpcSecretByteCount)
}

func generateS3AdminToken() (string, error) {
	return s3RandomBase64(s3AdminTokenByteCount)
}

func generateS3WebUiPassword() (string, error) {
	return s3RandomHex(s3WebUiPasswordByteCount)
}

type resolveS3PortsJob struct {
	ports   deployPortHolds
	payload *velez_api.CreateS3InstanceTaskPayload
}

func (j *resolveS3PortsJob) Do(ctx context.Context) error {
	request := j.payload.GetRequest()
	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	reservation := j.reservation()

	if (request.IsPortPublished == nil || request.GetIsPortPublished()) && j.payload.ExposedPort == nil {
		port, err := j.ports.hold(ctx, reservation, request.GetExposeToPort())
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.ExposedPort = &port
	}

	if request.GetEnableWebUi() && j.payload.WebUiExposedPort == nil {
		port, err := j.ports.hold(ctx, reservation, 0)
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.WebUiExposedPort = &port
	}

	if j.payload.AdminExposedPort == nil {
		port, err := j.ports.hold(ctx, reservation, 0)
		if err != nil {
			return rerrors.Wrap(err)
		}

		j.payload.AdminExposedPort = &port
	}

	return nil
}

func (j *resolveS3PortsJob) Rollback(_ context.Context) error {
	j.ports.release(
		j.reservation(), j.payload.GetExposedPort(), j.payload.GetAdminExposedPort(), j.payload.GetWebUiExposedPort(),
	)

	return nil
}

func (j *resolveS3PortsJob) reservation() ports.Reservation {
	request := j.payload.GetRequest()

	return newPortReservation(
		request.GetEnvironment(), domain.S3ServiceName(request.GetName()), j.payload.GetPortReservationId(),
	)
}

func exposeDescriptorPorts(descriptor *verv.Descriptor, hostPorts map[int]uint32) {
	ports := descriptor.Deployment.App.Ports

	for i := range ports {
		hostPort := hostPorts[ports[i].Port]
		if hostPort != 0 {
			ports[i].ExposeTo = int(hostPort)
		}
	}
}

func isS3PrimaryPort(port verv.Port) bool {
	return port.Port == domain.S3ApiContainerPort
}

func appendDescriptorPorts(descriptor *verv.Descriptor, ports []int) {
	for _, port := range ports {
		descriptorPort := verv.Port{Port: port, Protocol: verv.ProtocolTcp}

		descriptor.Deployment.App.Ports = append(descriptor.Deployment.App.Ports, descriptorPort)
	}
}

func renameDescriptorVolumes(descriptor *verv.Descriptor, names map[string]string) {
	volumes := descriptor.Deployment.App.Volumes

	for i := range volumes {
		newName, ok := names[volumes[i].Name]
		if ok {
			volumes[i].Name = newName
		}
	}
}

func attachS3Network(request *velez_api.CreateSmerd_Request, instanceName string) {
	if request.GetSettings() == nil {
		request.Settings = &velez_api.Container_Settings{}
	}

	networkBind := &velez_api.NetworkBind{NetworkName: domain.S3NetworkName(instanceName)}

	request.Settings.Network = append(request.Settings.Network, networkBind)
}

func setRequestEnv(request *velez_api.CreateSmerd_Request, values map[string]string) {
	if request.Env == nil {
		request.Env = make(map[string]string, len(values))
	}

	maps.Copy(request.GetEnv(), values)
}

func resolveS3Descriptor(
	ctx context.Context,
	boxes vervonomicon.BoxLookup,
	descriptorName, environment, box string,
	hostPorts map[int]uint32,
	volumeNames map[string]string,
	extraPorts []int,
) (verv.Descriptor, *velez_api.CreateSmerd_Request, error) {
	files, err := builtin.Read(descriptorName)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrapf(err, "error reading builtin %s descriptor", descriptorName)
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, environment)
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrapf(err, "error merging %s environment overlay", descriptorName)
	}

	descriptor.Source = verv.SourceKindBuiltin

	if box != "" {
		descriptor.Deployment.App.Box = box
	}

	apiPort, hasApiPort := hostPorts[domain.S3ApiContainerPort]
	if hasApiPort && apiPort == 0 {
		descriptor.Deployment.App.Ports = slices.DeleteFunc(descriptor.Deployment.App.Ports, isS3PrimaryPort)
	}

	appendDescriptorPorts(&descriptor, extraPorts)
	exposeDescriptorPorts(&descriptor, hostPorts)
	renameDescriptorVolumes(&descriptor, volumeNames)

	resolver := vervonomicon.NewBoxResolver(boxes)

	smerdRequest, err := resolver.ResolveRequest(ctx, descriptor, environment, "")
	if err != nil {
		return verv.Descriptor{}, nil, rerrors.Wrapf(err, "error resolving %s deploy request", descriptorName)
	}

	return descriptor, smerdRequest, nil
}

func renderGarageConfig(instanceName, region string) string {
	return fmt.Sprintf(
		garageConfigTemplate,
		domain.S3MetaPath,
		domain.S3DataPath,
		domain.S3RpcContainerPort,
		instanceName,
		domain.S3RpcContainerPort,
		region,
		domain.S3ApiContainerPort,
		domain.S3AdminContainerPort,
	)
}

type deployGarageJob struct {
	jobsEngine     taskWatcher
	boxes          vervonomicon.BoxLookup
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	secrets        secrets.Store
	payload        *velez_api.CreateS3InstanceTaskPayload
}

func (j *deployGarageJob) Do(ctx context.Context) error {
	request := j.payload.GetRequest()
	name := request.GetName()

	hostPorts := map[int]uint32{
		domain.S3ApiContainerPort:   j.payload.GetExposedPort(),
		domain.S3AdminContainerPort: j.payload.GetAdminExposedPort(),
	}

	volumeNames := map[string]string{
		s3MetaDescriptorVolume: domain.S3MetaVolumeName(name),
		s3DataDescriptorVolume: domain.S3DataVolumeName(name),
	}

	var extraPorts []int

	if request.GetEnableWebUi() {
		// The web ui sidecar shares this container's network namespace and cannot
		// publish ports itself, so garage publishes the web ui port.
		hostPorts[domain.S3WebUiContainerPort] = j.payload.GetWebUiExposedPort()
		extraPorts = append(extraPorts, domain.S3WebUiContainerPort)
	}

	descriptor, smerdRequest, err := resolveS3Descriptor(
		ctx, j.boxes, s3GarageDescriptorName, request.GetEnvironment(), request.GetBox(), hostPorts, volumeNames,
		extraPorts,
	)
	if err != nil {
		return rerrors.Wrap(err, "error building garage deploy request")
	}

	serviceName := domain.S3ServiceName(name)

	smerdRequest.Name = serviceName

	if smerdRequest.Labels == nil {
		smerdRequest.Labels = make(map[string]string)
	}

	smerdRequest.Labels[labels.VervServiceLabel] = serviceName
	smerdRequest.Labels[labels.DisplayNameLabel] = name
	smerdRequest.Labels[labels.S3InstanceLabel] = name

	if request.IsPortPublished != nil && !request.GetIsPortPublished() {
		vervonomicon.BindEnvironmentNetwork(smerdRequest)
	}

	attachS3Network(smerdRequest, name)

	config := renderGarageConfig(serviceName, s3Region(request))

	err = j.configResolver.WriteFile(ctx, smerdRequest, domain.S3ConfigPath, []byte(config))
	if err != nil {
		return rerrors.Wrap(err, "error writing garage config")
	}

	rpcSecret, err := j.secrets.Get(ctx, domain.S3RpcSecretRef(name))
	if err != nil {
		return rerrors.Wrap(err, "error reading rpc secret")
	}

	adminToken, err := j.secrets.Get(ctx, domain.S3AdminTokenSecretRef(name))
	if err != nil {
		return rerrors.Wrap(err, "error reading admin token")
	}

	secretEnv := map[string]string{
		envGarageRpcSecret:  rpcSecret,
		envGarageAdminToken: adminToken,
	}

	setRequestEnv(smerdRequest, secretEnv)

	deployReq := domain.CreateDeployReq{
		ServiceName:    serviceName,
		DisplayName:    name,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: smerdRequest,
			PortReservationId:   j.payload.GetPortReservationId(),
		},
	}

	entityId := SmerdEntityID(request.GetEnvironment(), serviceName)

	err = recordDeployBaseline(ctx, j.jobsEngine, j.payload, entityId)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.vervServices.CreateNewDeploy(ctx, deployReq)
	if err != nil {
		return rerrors.Wrap(err, "error creating garage deploy")
	}

	return nil
}

func waitForSmerdDeployAfter(
	ctx context.Context,
	jobsEngine taskWatcher,
	environment, serviceName string,
	afterTaskId int64,
) error {
	entityId := SmerdEntityID(environment, serviceName)

	watchCtx, cancel := context.WithTimeout(ctx, s3DeployWaitTimeout)
	defer cancel()

	err := waitForCreateSmerd(watchCtx, jobsEngine, entityId, afterTaskId)
	if err != nil {
		return rerrors.Wrapf(err, "error waiting for %s to deploy", serviceName)
	}

	return nil
}

func newGarageClient(
	ctx context.Context,
	runtimes container_runtime.RuntimeResolver,
	store secrets.Store,
	environment, instanceName string,
) (*garage.Client, error) {
	adminToken, err := store.Get(ctx, domain.S3AdminTokenSecretRef(instanceName))
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading admin token")
	}

	containerRuntime, err := runtimes.Runtime(ctx, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	adminUrl, err := garage.AdminUrl(ctx, containerRuntime, domain.S3ServiceName(instanceName))
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving garage admin url")
	}

	return garage.New(adminUrl, adminToken), nil
}

// Garage answers /health with 503 until a layout assigns the node a role, so
// /health is only waited on after the layout is applied.
func waitGarageHealthy(ctx context.Context, client *garage.Client) error {
	return pollGarage(ctx, client.Health, "timed out waiting for garage to become healthy")
}

func pollGarage(ctx context.Context, probe func(context.Context) error, timeoutMessage string) error {
	pollCtx, cancel := context.WithTimeout(ctx, s3HealthWaitTimeout)
	defer cancel()

	ticker := time.NewTicker(s3HealthPollInterval)
	defer ticker.Stop()

	for {
		err := probe(pollCtx)
		if err == nil {
			return nil
		}

		select {
		case <-pollCtx.Done():
			return rerrors.Wrap(err, timeoutMessage)
		case <-ticker.C:
		}
	}
}

type waitGarageJob struct {
	jobsEngine   taskWatcher
	payload      *velez_api.CreateS3InstanceTaskPayload
	vervServices service.VervServicesService
}

func (j *waitGarageJob) Do(ctx context.Context) error {
	request := j.payload.GetRequest()
	name := domain.S3ServiceName(request.GetName())
	environment := request.GetEnvironment()

	err := waitForSmerdDeployAfter(ctx, j.jobsEngine, environment, name, j.payload.GetDeployBaselineTaskId())
	if err == nil {
		return nil
	}

	if portInUseMessage.MatchString(err.Error()) {
		// The failed deploy leaves a service record, which would reject the
		// corrected create request. Remove refuses if an instance exists.
		remove := domain.RemoveServiceReq{Name: name, Environment: environment}

		removeErr := j.vervServices.Remove(ctx, remove)
		if removeErr != nil {
			return rerrors.Join(err, removeErr)
		}
	}

	return rerrors.Wrap(err, "error waiting for garage deploy")
}

type applyGarageLayoutJob struct {
	runtimes container_runtime.RuntimeResolver
	secrets  secrets.Store
	payload  *velez_api.CreateS3InstanceTaskPayload
}

func (j *applyGarageLayoutJob) Do(ctx context.Context) error {
	request := j.payload.GetRequest()

	client, err := newGarageClient(ctx, j.runtimes, j.secrets, request.GetEnvironment(), request.GetName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	status, err := client.GetClusterStatus(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error getting garage cluster status")
	}

	if len(status.Nodes) == 0 {
		return rerrors.Wrap(errGarageNoNodes)
	}

	node := status.Nodes[0]

	j.payload.NodeId = &node.Id

	if node.Role != nil {
		return waitGarageHealthy(ctx, client)
	}

	layout, err := client.GetClusterLayout(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error getting garage cluster layout")
	}

	// Capacity is only a relative weight between nodes; a single node ignores it.
	capacity := s3LayoutNominalCapacity

	role := garage.NodeRoleAssign{
		Id:       node.Id,
		Zone:     s3LayoutZone,
		Capacity: &capacity,
		Tags:     []string{},
	}

	roles := []garage.NodeRoleAssign{role}

	err = client.UpdateClusterLayout(ctx, roles)
	if err != nil {
		return rerrors.Wrap(err, "error staging garage layout")
	}

	err = client.ApplyClusterLayout(ctx, layout.Version+1)
	if err != nil {
		return rerrors.Wrap(err, "error applying garage layout")
	}

	return waitGarageHealthy(ctx, client)
}

func s3InternalUrl(instanceName string, port int) string {
	hostPort := net.JoinHostPort(instanceName, strconv.Itoa(port))

	return "http://" + hostPort
}
