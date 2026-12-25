package jobs

import (
	"bytes"
	"context"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/ports"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	CreateHaproxyInstanceAction     = "create_haproxy_instance"
	stepValidateHaproxyMaster       = "validate_master"
	stepResolveHaproxyPorts         = "resolve_ports"
	stepDeployHaproxy               = "deploy_haproxy"
	stepRecordHaproxyDeployBaseline = "record_deploy_baseline"
	stepWaitHaproxy                 = "wait_haproxy"
	stepAwaitHaproxyStable          = "await_stable"

	haproxyDescriptorName   = "haproxy"
	haproxyDescriptorVolume = "haproxy-config"
	haproxyConfigTemplate   = `defaults
    mode tcp
    timeout connect 5s
    timeout client 0
    timeout server 0

listen pg
    bind *:{{.Port}}
{{- if .User}}
    option pgsql-check user {{.User}}
{{- end}}
{{- if .IsBalanced}}
    balance roundrobin
{{- end}}
{{- range .Backends}}
{{- if .HasCredentials}}
    # PostgreSQL credentials for {{.Name}}: user={{quote .User}} password={{quote .Password}}
{{- end}}
    server {{.Name}} {{.Address}} check{{if .IsBackup}} backup{{end}}
{{- end}}
`
)

var (
	haproxyTemplate = template.Must(template.New("haproxy.cfg").
			Funcs(template.FuncMap{"quote": strconv.Quote}).Parse(haproxyConfigTemplate))
	haproxyMasterNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
)

type createHaproxyInstanceHandler struct {
	nodeClients    node_clients.NodeClients
	dataStorage    storage.Storage
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	jobsEngine     Engine
	runtimes       container_runtime.RuntimeResolver
	addressBook    service.AddressBook
}

func NewCreateHaproxyInstanceHandler(
	nodeClients node_clients.NodeClients,
	dataStorage storage.Storage,
	vervServices service.VervServicesService,
	configResolver service.ServiceConfigResolver,
	jobsEngine Engine,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &createHaproxyInstanceHandler{
		nodeClients:    nodeClients,
		dataStorage:    dataStorage,
		vervServices:   vervServices,
		configResolver: configResolver,
		jobsEngine:     jobsEngine,
		runtimes:       runtimes,
		addressBook:    addressBook,
	}
}

func (h *createHaproxyInstanceHandler) Action() string {
	return CreateHaproxyInstanceAction
}

func (h *createHaproxyInstanceHandler) NewContext() TaskContext {
	return &velez_api.CreateHaproxyInstanceTaskPayload{}
}

func (h *createHaproxyInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.CreateHaproxyInstanceTaskPayload)
	if !ok {
		panic("create_haproxy_instance: BuildJobs called with mismatched TaskContext type")
	}

	request := payload.GetRequest()
	serviceName := domain.HaproxyServiceName(request.GetName())

	return []NamedJob{
		{
			Name: stepValidateHaproxyMaster,
			Job: &validateHaproxyMasterJob{
				dataStorage:   h.dataStorage,
				runtimes:      h.runtimes,
				environment:   request.GetEnvironment(),
				master:        request.GetMasterPgInstance(),
				target:        request.GetConnectionTarget(),
				isBackendList: request.GetMasterPgInstance() == "" || len(request.GetBackends()) != 0,
			},
		},
		{
			Name: stepResolveHaproxyPorts,
			Job: &resolveHaproxyPortsJob{
				ports:   deployPortHolds{manager: h.nodeClients.PortManager()},
				payload: payload,
			},
		},
		{
			Name: stepRecordHaproxyDeployBaseline,
			Job: &recordHaproxyDeployBaselineJob{
				jobsEngine: h.jobsEngine,
				payload:    payload,
				entityId:   SmerdEntityID(request.GetEnvironment(), serviceName),
			},
		},
		{
			Name: stepDeployHaproxy,
			Job: &deployHaproxyJob{
				boxes:          h.dataStorage.ResourceBoxes(),
				dataStorage:    h.dataStorage,
				vervServices:   h.vervServices,
				configResolver: h.configResolver,
				payload:        payload,
				runtimes:       h.runtimes,
			},
		},
		{
			Name: stepWaitHaproxy,
			Job: &waitHaproxyJob{
				payload:     payload,
				jobsEngine:  h.jobsEngine,
				environment: request.GetEnvironment(),
				serviceName: serviceName,
			},
		},
		{
			Name: stepAwaitHaproxyStable,
			Job: &awaitHaproxyStableJob{
				runtimes:    h.runtimes,
				environment: request.GetEnvironment(),
				serviceName: serviceName,
			},
		},
		{
			Name: stepSyncAddresses,
			Job:  &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(serviceName)},
		},
	}
}

type validateHaproxyMasterJob struct {
	dataStorage   storage.Storage
	runtimes      container_runtime.RuntimeResolver
	environment   string
	master        string
	target        *velez_api.HaproxyConnectionTarget
	isBackendList bool
}

func (j *validateHaproxyMasterJob) Do(ctx context.Context) error {
	if j.isBackendList {
		return nil
	}

	if !haproxyMasterNamePattern.MatchString(j.master) {
		return rerrors.Wrap(user_errors.ErrHaproxyInvalidMaster)
	}

	svc, err := j.dataStorage.Services().GetByName(ctx, j.master)
	if err != nil {
		return rerrors.Wrap(err, "error getting PostgreSQL instance service")
	}

	_, err = j.dataStorage.PgInstances().GetPgInstanceByServiceID(ctx, svc.ID)
	if err != nil {
		return rerrors.Wrap(err, "error getting PostgreSQL instance")
	}

	address, err := haproxyEndpointAddress(j.target)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if address != "" {
		return nil
	}

	// The backend name is a Docker DNS alias scoped to the environment network.
	runtime, err := j.runtimes.Runtime(ctx, j.environment)
	if err != nil {
		return rerrors.Wrap(err, "error resolving HAProxy container runtime")
	}

	req := &velez_api.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: j.master},
	}

	containers, err := runtime.ListContainers(ctx, req)
	if err != nil {
		return rerrors.Wrap(err, "error listing PostgreSQL containers")
	}

	if len(containers) == 0 {
		return rerrors.Wrap(user_errors.ErrHaproxyMasterEnvironment)
	}

	return nil
}

// haproxyMasterUsername reads the master pg instance's login role. haproxy:lts
// refuses to start on `option pgsql-check` without `user <username>`, and the
// named role must exist on the backend for the check to authenticate.
func haproxyMasterUsername(ctx context.Context, dataStorage storage.Storage, master string) (string, error) {
	pg, err := haproxyMasterInstance(ctx, dataStorage, master)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return pg.Username, nil
}

func haproxyMasterInstance(ctx context.Context, dataStorage storage.Storage, master string) (domain.PgInstance, error) {
	svc, err := dataStorage.Services().GetByName(ctx, master)
	if err != nil {
		return domain.PgInstance{}, rerrors.Wrap(err, "error getting PostgreSQL instance service")
	}

	pg, err := dataStorage.PgInstances().GetPgInstanceByServiceID(ctx, svc.ID)
	if err != nil {
		return domain.PgInstance{}, rerrors.Wrap(err, "error getting PostgreSQL instance")
	}

	return pg, nil
}

type resolveHaproxyPortsJob struct {
	ports   deployPortHolds
	payload *velez_api.CreateHaproxyInstanceTaskPayload
}

func (j *resolveHaproxyPortsJob) Do(ctx context.Context) error {
	request := j.payload.GetRequest()
	if request.PublishPort == nil || !request.GetPublishPort() || request.GetSidecarContainerId() != "" {
		return nil
	}

	if j.payload.GetPortReservationId() == "" {
		j.payload.PortReservationId = uuid.NewString()
	}

	if j.payload.ExposedPort != nil {
		return nil
	}

	port, err := j.ports.hold(ctx, j.reservation(), request.GetPort())
	if err != nil {
		return rerrors.Wrap(err)
	}

	j.payload.ExposedPort = &port

	return nil
}

func (j *resolveHaproxyPortsJob) Rollback(_ context.Context) error {
	if j.payload.GetPortReservationId() != "" && j.payload.ExposedPort != nil {
		port := j.payload.GetExposedPort()

		j.ports.release(j.reservation(), port)
		j.ports.manager.UnlockPorts([]uint32{port})
	}

	return nil
}

func (j *resolveHaproxyPortsJob) reservation() ports.Reservation {
	request := j.payload.GetRequest()

	return newPortReservation(
		request.GetEnvironment(), domain.HaproxyServiceName(request.GetName()), j.payload.GetPortReservationId(),
	)
}

type deployHaproxyJob struct {
	boxes          vervonomicon.BoxLookup
	dataStorage    storage.Storage
	vervServices   service.VervServicesService
	configResolver service.ServiceConfigResolver
	payload        *velez_api.CreateHaproxyInstanceTaskPayload
	request        *velez_api.CreateHaproxyInstance_Request
	runtimes       container_runtime.RuntimeResolver
}

func (j *deployHaproxyJob) Do(ctx context.Context) error {
	if j.request == nil {
		j.request = j.payload.GetRequest()
	}

	port := uint32(domain.HaproxyDefaultPort)
	if j.request.GetEngine() == velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB {
		port = domain.HaproxyDefaultCouchdbPort
	}

	if j.request.Port != nil {
		port = j.request.GetPort()
	}

	if j.payload != nil && j.payload.ExposedPort != nil {
		port = j.payload.GetExposedPort()
	}

	sidecarId := j.request.GetSidecarContainerId()

	port, err := j.resolveSidecarPort(ctx, sidecarId, port)
	if err != nil {
		return rerrors.Wrap(err)
	}

	config, networkName, networkIds, metaContent, err := j.prepareConfigForEngine(ctx, port)
	if err != nil {
		return rerrors.Wrap(err)
	}

	descriptor, err := haproxyDescriptor(j.request, port)
	if err != nil {
		return rerrors.Wrap(err)
	}

	resolver := vervonomicon.NewBoxResolver(j.boxes)

	smerdRequest, err := resolver.ResolveRequest(ctx, descriptor, j.request.GetEnvironment(), "")
	if err != nil {
		return rerrors.Wrap(err, "error resolving HAProxy deploy request")
	}

	name := j.request.GetName()
	serviceName := domain.HaproxyServiceName(name)

	smerdRequest.Name = serviceName
	smerdRequest.Labels[labels.VervServiceLabel] = serviceName
	smerdRequest.Labels[labels.DisplayNameLabel] = name
	smerdRequest.Labels[labels.HaproxyInstanceLabel] = name

	if j.request.GetEngine() == velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB {
		smerdRequest.Labels[labels.HaproxyEngineLabel] = domain.HaproxyCouchdbEngineLabel
	}

	if sidecarId != "" {
		smerdRequest.Labels[labels.HaproxyNetworkOwnerLabel] = sidecarId
	} else if len(smerdRequest.GetSettings().GetPorts()) == 0 {
		vervonomicon.BindEnvironmentNetwork(smerdRequest)
	}

	if len(networkIds) > 0 {
		smerdRequest.Labels[labels.HaproxyNetworkIdsLabel] = strings.Join(networkIds, ",")
	}

	if sidecarId == "" && networkName != "" && networkName != env.VervNetwork {
		bind := &velez_api.NetworkBind{NetworkName: networkName}

		smerdRequest.Settings.Network = append(smerdRequest.Settings.Network, bind)
	}

	err = j.configResolver.WriteFile(ctx, smerdRequest, domain.HaproxyConfigPath, config)
	if err != nil {
		return rerrors.Wrap(err, "error writing HAProxy config")
	}

	if len(metaContent) > 0 {
		err = j.configResolver.WriteFile(ctx, smerdRequest, domain.HaproxyBackendsMetaPath, metaContent)
		if err != nil {
			return rerrors.Wrap(err, "error writing CouchDB backends metadata")
		}
	}

	portReservationId := ""
	if j.payload != nil {
		portReservationId = j.payload.GetPortReservationId()

		if portReservationId != "" {
			smerdRequest.Labels[labels.HaproxyPortReservationLabel] = portReservationId
		}
	}

	deployReq := domain.CreateDeployReq{
		ServiceName:    serviceName,
		DisplayName:    name,
		VervDescriptor: &descriptor,
		LaunchSmerd: domain.LaunchSmerd{
			CreateSmerd_Request: smerdRequest,
			PortReservationId:   portReservationId,
		},
	}

	err = j.vervServices.CreateNewDeploy(ctx, deployReq)
	if err != nil {
		return rerrors.Wrap(err, "error creating HAProxy deploy")
	}

	return nil
}

func (j *deployHaproxyJob) resolveSidecarPort(ctx context.Context, sidecarId string, port uint32) (uint32, error) {
	if sidecarId == "" {
		return port, nil
	}

	sidecar, err := inspectHaproxySidecar(ctx, j.runtimes, sidecarId, j.request.GetName())
	if err != nil {
		return 0, rerrors.Wrap(err)
	}

	isAutomatic := j.request.PublishPort != nil && j.request.GetPublishPort() && j.request.Port == nil &&
		(j.payload == nil || j.payload.ExposedPort == nil)
	if isAutomatic {
		port, err = haproxySidecarPublishedPort(sidecar)
		if err != nil {
			return 0, rerrors.Wrap(err)
		}
	}

	if (j.request.PublishPort == nil || j.request.GetPublishPort()) && !sidecarPublishesHaproxyPort(sidecar, port) {
		return 0, user_errors.New("The VCN sidecar does not publish the chosen HAProxy listener port")
	}

	return port, nil
}

func haproxyDescriptor(request *velez_api.CreateHaproxyInstance_Request, port uint32) (verv.Descriptor, error) {
	files, err := builtin.Read(haproxyDescriptorName)
	if err != nil {
		return verv.Descriptor{}, rerrors.Wrap(err, "error reading HAProxy descriptor")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, request.GetEnvironment())
	if err != nil {
		return verv.Descriptor{}, rerrors.Wrap(err, "error merging HAProxy environment overlay")
	}

	descriptor.Source = verv.SourceKindBuiltin
	if request.GetBox() != "" {
		descriptor.Deployment.App.Box = request.GetBox()
	}

	if request.GetSidecarContainerId() != "" || (request.PublishPort != nil && !request.GetPublishPort()) {
		descriptor.Deployment.App.Ports = nil
	} else {
		for i := range descriptor.Deployment.App.Ports {
			mapping := &descriptor.Deployment.App.Ports[i]

			mapping.Port = int(port)
			mapping.ExposeTo = int(port)
		}
	}

	volumeNames := map[string]string{haproxyDescriptorVolume: domain.HaproxyConfigVolumeName(request.GetName())}
	renameDescriptorVolumes(&descriptor, volumeNames)

	return descriptor, nil
}

type recordHaproxyDeployBaselineJob struct {
	jobsEngine taskWatcher
	payload    *velez_api.CreateHaproxyInstanceTaskPayload
	entityId   string
}

func (j *recordHaproxyDeployBaselineJob) Do(ctx context.Context) error {
	return recordDeployBaseline(ctx, j.jobsEngine, j.payload, j.entityId)
}

type waitHaproxyJob struct {
	payload     *velez_api.CreateHaproxyInstanceTaskPayload
	jobsEngine  taskWatcher
	environment string
	serviceName string
}

func (j *waitHaproxyJob) Do(ctx context.Context) error {
	return waitForSmerdDeployAfter(
		ctx, j.jobsEngine, j.environment, j.serviceName, j.payload.GetDeployBaselineTaskId(),
	)
}

func renderHaproxyConfig(port uint32, master, user string) ([]byte, error) {
	return renderHaproxyConfigForTarget(port, master, user, "")
}

func renderHaproxyConfigForTarget(port uint32, master, user, address string) ([]byte, error) {
	if port == 0 || port > domain.HaproxyMaxPort {
		return nil, rerrors.Wrap(user_errors.ErrHaproxyInvalidPort)
	}

	if !haproxyMasterNamePattern.MatchString(master) {
		return nil, rerrors.Wrap(user_errors.ErrHaproxyInvalidMaster)
	}

	if !haproxyMasterNamePattern.MatchString(user) {
		return nil, rerrors.New("HAProxy master pg instance has an unusable username: " + user)
	}

	if address == "" {
		address = net.JoinHostPort(master, "5432")
	}

	servers := []haproxyBackend{{Name: master, Address: address}}

	return renderHaproxyBackends(port, user, servers)
}

func renderHaproxyBackends(port uint32, user string, servers []haproxyBackend) ([]byte, error) {
	params := struct {
		Port       uint32
		User       string
		Backends   []haproxyBackend
		IsBalanced bool
	}{
		Port: port, User: user, Backends: servers,
		IsBalanced: slices.ContainsFunc(servers, func(backend haproxyBackend) bool { return backend.IsBalanced }),
	}

	var config bytes.Buffer

	err := haproxyTemplate.Execute(&config, params)
	if err != nil {
		return nil, rerrors.Wrap(err, "error rendering HAProxy config")
	}

	return config.Bytes(), nil
}

func (j *deployHaproxyJob) prepareConfigForEngine(
	ctx context.Context, port uint32,
) ([]byte, string, []string, []byte, error) {
	if j.request.GetEngine() == velez_api.HaproxyEngine_HAPROXY_ENGINE_COUCHDB {
		config, metaContent, networkIds, err := j.prepareCouchdbConfig(ctx, port)
		if err != nil {
			return nil, "", nil, nil, rerrors.Wrap(err)
		}

		return config, "", networkIds, metaContent, nil
	}

	config, networkName, networkIds, err := j.prepareConfig(ctx, port)
	if err != nil {
		return nil, "", nil, nil, rerrors.Wrap(err)
	}

	return config, networkName, networkIds, nil, nil
}

func (j *deployHaproxyJob) prepareConfig(ctx context.Context, port uint32) ([]byte, string, []string, error) {
	if len(j.request.GetBackends()) == 0 && j.request.GetMasterPgInstance() != "" {
		config, networkName, err := j.prepareLegacyConfig(ctx, port)
		if err != nil {
			return nil, "", nil, rerrors.Wrap(err)
		}

		return config, networkName, nil, nil
	}

	servers := make([]haproxyBackend, 0, len(j.request.GetBackends()))
	names := make(map[string]struct{})

	var networkIds []string

	for index, backend := range j.request.GetBackends() {
		name := backend.GetName()
		if !haproxyMasterNamePattern.MatchString(name) {
			return nil, "", nil, user_errors.New("Enter a valid PostgreSQL backend name")
		}

		if _, exists := names[name]; exists {
			return nil, "", nil, user_errors.New("PostgreSQL backend names must be unique")
		}

		names[name] = struct{}{}

		role := backend.GetRole()
		if (index == 0 && role != velez_api.PgBackend_PRIMARY) ||
			(index != 0 && role != velez_api.PgBackend_BACKUP && role != velez_api.PgBackend_BALANCED) {
			return nil, "", nil, user_errors.New(
				"The first backend must be primary. Choose backup or balanced for each additional backend.",
			)
		}

		if backend.GetConnectionTarget().GetTailscaleEndpoint() != nil && j.request.GetSidecarContainerId() == "" {
			return nil, "", nil, user_errors.New("Set up a VCN sidecar before adding a Tailscale backend")
		}

		server, err := resolveHaproxyBackend(ctx, j.dataStorage, j.runtimes, backend, j.request.GetEnvironment())
		if err != nil {
			return nil, "", nil, rerrors.Wrap(err, "error resolving PostgreSQL backend "+name)
		}

		servers = append(servers, server)
		if server.network.Id != "" && !slices.Contains(networkIds, server.network.Id) {
			networkIds = append(networkIds, server.network.Id)
		}
	}

	config, err := renderHaproxyBackends(port, "", servers)
	if err != nil {
		return nil, "", nil, rerrors.Wrap(err)
	}

	return config, "", networkIds, nil
}

func (j *deployHaproxyJob) prepareLegacyConfig(ctx context.Context, port uint32) ([]byte, string, error) {
	user, err := haproxyMasterUsername(ctx, j.dataStorage, j.request.GetMasterPgInstance())
	if err != nil {
		return nil, "", rerrors.Wrap(err, "error resolving HAProxy master username")
	}

	master := j.request.GetMasterPgInstance()
	target := j.request.GetConnectionTarget()

	address, err := haproxyEndpointAddress(target)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	networkName := target.GetDockerNetwork()
	if networkName != "" {
		runtime, runtimeErr := j.runtimes.Runtime(ctx, j.request.GetEnvironment())
		if runtimeErr != nil {
			return nil, "", rerrors.Wrap(runtimeErr, "error resolving HAProxy container runtime")
		}

		shared, targetErr := resolveHaproxyDockerTarget(ctx, runtime, master, networkName)
		if targetErr != nil {
			return nil, "", rerrors.Wrap(targetErr)
		}

		address = net.JoinHostPort(shared.host, "5432")
	}

	config, err := renderHaproxyConfigForTarget(port, master, user, address)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	return config, networkName, nil
}
