package jobs

import (
	"context"
	"slices"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/makosh/pkg/makosh_be"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/local_state"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	ConnectServiceToVpnAction = "connect_service_to_vpn"

	defaultLoginServerUrl = "https://vcn.redsock.ru"

	stepCheckSidecar        = "check_sidecar"
	stepResolveVcnNetwork   = "resolve_vcn_network"
	stepPrepareNamespace    = "prepare_namespace"
	stepGetClientKey        = "get_client_key"
	stepGetLoginServerURL   = "get_login_server_url"
	stepPrepareSidecarImage = "prepare_image"
	stepStartSidecar        = "start_container"
	stepAddMakoshRecord     = "add_makosh_record"
)

// Accessor interfaces the connect_service_to_vpn jobs need from their
// TaskContext. *velez_api.ConnectServiceToVpnTaskPayload satisfies all of
// them. containerIDAccessor is declared in create_smerd.go and reused here
// as-is.

type connectServiceToVpnRequestAccessor interface {
	GetServiceName() string
	GetClientKey() string
}

type namespaceIDAccessor interface {
	GetNamespaceId() string
	SetNamespaceId(namespaceId string)
}

type clientKeyAccessor interface {
	GetClientKey() string
	SetClientKey(key string)
}

type loginServerURLAccessor interface {
	GetLoginServerUrl() string
	SetLoginServerUrl(serverUrl string)
}

type VcnNetworkConnector interface {
	Connection(ctx context.Context, id string) (loginUrl, authKey string, err error)
}

type connectServiceToVpnHandler struct {
	nodeClients      node_clients.NodeClients
	vpnClient        cluster_clients.VervClosedNetworkClient
	serviceDiscovery cluster_clients.ServiceDiscovery
	runtimes         container_runtime.RuntimeResolver
	addressBook      service.AddressBook
	networks         VcnNetworkConnector
}

func NewConnectServiceToVpnHandler(
	nodeClients node_clients.NodeClients,
	vpnClient cluster_clients.VervClosedNetworkClient,
	serviceDiscovery cluster_clients.ServiceDiscovery,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
	networkServices ...VcnNetworkConnector,
) TaskHandler {
	var networks VcnNetworkConnector

	if len(networkServices) != 0 {
		networks = networkServices[0]
	}

	return &connectServiceToVpnHandler{
		nodeClients:      nodeClients,
		vpnClient:        vpnClient,
		serviceDiscovery: serviceDiscovery,
		runtimes:         runtimes,
		addressBook:      addressBook,
		networks:         networks,
	}
}

func (h *connectServiceToVpnHandler) Action() string {
	return ConnectServiceToVpnAction
}

func (h *connectServiceToVpnHandler) NewContext() TaskContext {
	return &velez_api.ConnectServiceToVpnTaskPayload{}
}

// BuildJobs folds do_connect_service_to_vpn.go's inline env-append closure
// step into createSidecarContainerJob (question-worthy per
// docs/jobs_migrations/questions.md #2's precedent for copy_to_volume: it's
// pure logic with no side effect of its own, so it doesn't need its own
// checkpoint row) - 9 pipeline steps become 8 named jobs.
func (h *connectServiceToVpnHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.ConnectServiceToVpnTaskPayload)
	if !ok {
		panic("connect_service_to_vpn: BuildJobs called with mismatched TaskContext type")
	}

	serviceName := payload.GetServiceName()
	containerName := serviceName + "-" + patterns.TailscaleSidecarSuffix

	hostname := payload.GetHostname()
	if hostname == "" {
		hostname = strings.ReplaceAll(containerName, "_", "-")
	}

	launchContainer := patterns.TailScaleContainerSidecar(serviceName)

	rootService := ""
	if payload.GetResolveServiceContainer() {
		rootService = serviceName
	}

	check := NamedJob{
		Name: stepCheckSidecar,
		Job: &checkSidecarExistJob{
			docker:      h.nodeClients.Docker(),
			sidecarName: containerName,
			isExact:     payload.GetNetworkId() != "",
		},
	}
	jobs := append([]NamedJob{check}, h.connectionJobs(payload)...)

	remaining := []NamedJob{
		{
			Name: stepPrepareSidecarImage,
			Job: &prepareSidecarImageJob{
				runtimes: h.runtimes,
				req:      &launchContainer,
			},
		},
		{
			Name: stepCreateLoaderContainer,
			Job: &createSidecarContainerJob{
				nodeClients:     h.nodeClients,
				runtimes:        h.runtimes,
				rootService:     rootService,
				launchContainer: &launchContainer,
				containerName:   containerName,
				hostname:        hostname,
				clientKey:       payload,
				loginURL:        payload,
				ctx:             payload,
			},
		},
		{
			Name: stepStartSidecar,
			Job: &startSidecarContainerJob{
				dockerAPI: h.nodeClients.Docker().Client(),
				ctx:       payload,
			},
		},
		{
			Name: stepAddMakoshRecord,
			Job: &addMakoshRecordJob{
				sd:          h.serviceDiscovery,
				serviceName: serviceName,
				hostname:    hostname,
			},
		},
		{
			Name: stepSyncAddresses,
			Job: &syncAddressesJob{
				addressBook: h.addressBook,
				root:        staticRootService(serviceName),
			},
		},
	}

	return append(jobs, remaining...)
}

func (h *connectServiceToVpnHandler) provisionSidecar(
	ctx context.Context, serviceName, hostId string, sidecar verv.Sidecar, env []string, authKey string,
) error {
	payload, err := vcnSidecarPayload(serviceName, sidecar, authKey)
	if err != nil {
		return rerrors.Wrap(err)
	}

	jobs := h.BuildJobs(payload)

	var completed []NamedJob

	for _, entry := range jobs {
		switch job := entry.Job.(type) {
		case *checkSidecarExistJob:
			job.sidecarName = sidecar.Name
			job.isExact = true
		case *createSidecarContainerJob:
			job.containerName = sidecar.Name
			job.rootService = ""
			job.launchContainer.Image = sidecar.Image
			job.launchContainer.HostConfig.NetworkMode = container.NetworkMode("container:" + hostId)
			job.launchContainer.Labels[labels.VervServiceLabel] = serviceName
			job.launchContainer.Env = mergeSidecarEnv(job.launchContainer.Env, env)
		}

		err := entry.Job.Do(ctx)
		if err != nil {
			for _, v := range slices.Backward(completed) {
				rollback, ok := v.Job.(RollbackableJob)
				if ok {
					err = rerrors.Join(err, rollback.Rollback(ctx))
				}
			}

			return rerrors.Wrap(err, "error provisioning VCN sidecar at "+entry.Name)
		}

		completed = append(completed, entry)
	}

	return nil
}

func vcnSidecarPayload(
	serviceName string, sidecar verv.Sidecar, authKey string,
) (*velez_api.ConnectServiceToVpnTaskPayload, error) {
	if sidecar.Vcn == nil {
		return nil, rerrors.New("VCN sidecar configuration is missing")
	}

	if sidecar.Vcn.IsAuthKeyRequired && authKey == "" {
		return nil, rerrors.New("VCN sidecar requires a supplied auth key; reconnect the service with its auth key")
	}

	payload := &velez_api.ConnectServiceToVpnTaskPayload{
		ServiceName:    serviceName,
		Hostname:       &sidecar.Vcn.Hostname,
		NetworkId:      &sidecar.Vcn.NetworkId,
		LoginServerUrl: &sidecar.Vcn.LoginServer,
		ClientKey:      &authKey,
	}

	return payload, nil
}

func (h *connectServiceToVpnHandler) resumeSidecar(
	ctx context.Context, runtime container_runtime.ContainerRuntime, serviceName string, sidecar verv.Sidecar,
) error {
	if sidecar.Vcn == nil {
		return rerrors.New("VCN sidecar configuration is missing")
	}

	isRunning, exists, err := runtime.IsContainerRunning(ctx, sidecar.Name)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting VCN sidecar")
	}

	if !exists {
		return rerrors.New("VCN sidecar disappeared before resuming")
	}

	if !isRunning {
		err = runtime.Start(ctx, sidecar.Name)
		if err != nil {
			return rerrors.Wrap(err, "error starting VCN sidecar")
		}
	}

	hostname := sidecar.Vcn.Hostname
	if hostname == "" {
		hostname = strings.ReplaceAll(serviceName+"-"+patterns.TailscaleSidecarSuffix, "_", "-")
	}

	register := &addMakoshRecordJob{sd: h.serviceDiscovery, serviceName: serviceName, hostname: hostname}

	err = register.Do(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error registering VCN sidecar")
	}

	addresses := &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(serviceName)}

	err = addresses.Do(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error syncing VCN sidecar addresses")
	}

	return nil
}

func mergeSidecarEnv(base, override []string) []string {
	values := make(map[string]string, len(base)+len(override))
	for _, entry := range append(base, override...) {
		key, _, ok := strings.Cut(entry, "=")
		if ok && key != "TS_AUTHKEY" && key != "TS_HOSTNAME" && key != "TS_EXTRA_ARGS" {
			values[key] = entry
		}
	}

	result := make([]string, 0, len(values))
	for _, entry := range values {
		result = append(result, entry)
	}

	return result
}

func (h *connectServiceToVpnHandler) connectionJobs(payload *velez_api.ConnectServiceToVpnTaskPayload) []NamedJob {
	if payload.GetNetworkId() != "" {
		return []NamedJob{
			{Name: stepResolveVcnNetwork, Job: &resolveVcnNetworkJob{networks: h.networks, payload: payload}},
		}
	}

	return []NamedJob{
		{
			Name: stepPrepareNamespace,
			Job: &prepareNamespaceJob{
				vpnClient: h.vpnClient,
				req:       payload,
				ctx:       payload,
			},
		},
		{
			Name: stepGetClientKey,
			Job: &getClientKeyJob{
				vpnClient: h.vpnClient,
				namespace: payload,
				ctx:       payload,
			},
		},
		{
			Name: stepGetLoginServerURL,
			Job: &getLoginServerURLJob{
				state: h.nodeClients.LocalStateManager(),
				ctx:   payload,
			},
		},
	}
}

type resolveVcnNetworkJob struct {
	networks VcnNetworkConnector
	payload  *velez_api.ConnectServiceToVpnTaskPayload
}

func (j *resolveVcnNetworkJob) Do(ctx context.Context) error {
	if j.networks == nil {
		return rerrors.Wrap(user_errors.ErrVcnNetworkServiceUnavailable)
	}

	loginUrl, key, err := j.networks.Connection(ctx, j.payload.GetNetworkId())
	if err != nil {
		return rerrors.Wrap(err, "error resolving VPN network connection")
	}

	j.payload.SetLoginServerUrl(loginUrl)
	j.payload.SetClientKey(key)

	return nil
}

// checkSidecarExistJob carries over the deleted
// internal/pipelines/steps/network_steps.CheckSidecarExist verbatim: it
// short-circuits when the sidecar is already up and prunes a dead one
// otherwise.
type checkSidecarExistJob struct {
	docker node_clients.Docker

	sidecarName string
	isExact     bool
}

func (j *checkSidecarExistJob) Do(ctx context.Context) error {
	if j.isExact {
		return j.checkExact(ctx)
	}

	// Check if there is a headscale to connect to
	r := &velez_api.ListSmerds_Request{
		Name: &j.sidecarName,
	}

	// Sidecars are node-level, not environment-scoped, so this lookup spans
	// every environment (empty suffix).
	conts, err := j.docker.ListContainers(ctx, r, "")
	if err != nil {
		return rerrors.Wrap(err, "error listing container")
	}

	if len(conts) == 0 {
		return nil
	}

	if conts[0].State == dockerContainerStatusRunning {
		return rerrors.Wrap(user_errors.ErrSidecarAlreadyRunning)
	}

	err = j.docker.Remove(ctx, conts[0].ID)
	if err != nil {
		return rerrors.Wrap(err, "error removing dead container")
	}

	return nil
}

func (j *checkSidecarExistJob) checkExact(ctx context.Context) error {
	info, err := j.docker.Client().ContainerInspect(ctx, j.sidecarName)
	if errdefs.IsNotFound(err) {
		return nil
	}

	if err != nil {
		return rerrors.Wrap(err, "error inspecting sidecar container")
	}

	if info.State != nil && info.State.Running {
		return rerrors.Wrap(user_errors.ErrSidecarAlreadyRunning)
	}

	err = j.docker.Remove(ctx, info.ID)
	if err != nil {
		return rerrors.Wrap(err, "error removing dead sidecar")
	}

	return nil
}

type prepareNamespaceJob struct {
	vpnClient cluster_clients.VervClosedNetworkClient

	req connectServiceToVpnRequestAccessor
	ctx namespaceIDAccessor
}

func (j *prepareNamespaceJob) Do(ctx context.Context) error {
	if j.req.GetClientKey() != "" {
		return nil
	}

	serviceName := j.req.GetServiceName()

	namespace, err := j.vpnClient.GetNamespace(ctx, serviceName)
	if err != nil {
		return rerrors.Wrap(err, "error getting vcs namespace when preparing")
	}

	if namespace.Id == "" {
		namespace, err = j.vpnClient.CreateNamespace(ctx, serviceName)
		if err != nil {
			return rerrors.Wrap(err, "error creating vcs namespace when preparing")
		}
	}

	j.ctx.SetNamespaceId(namespace.Id)

	return nil
}

type getClientKeyJob struct {
	vpnClient cluster_clients.VervClosedNetworkClient

	namespace namespaceIDAccessor
	ctx       clientKeyAccessor
}

// Do mirrors network_steps.GetClientKey, except do_connect_service_to_vpn.go's
// original "existing key found" branch (`h.keyResponse = &authKey.Key`)
// reassigns the step's own pointer field instead of writing through it, so
// the found key was silently never returned to the caller - the pipeline
// always fell through to issuing a brand-new key. The Set-based job model
// makes that bug structurally unreproducible (SetClientKey always writes the
// value), so this job returns the existing key correctly. Flagged as a
// behavior improvement, not a deliberate migration decision.
func (j *getClientKeyJob) Do(ctx context.Context) error {
	if j.ctx.GetClientKey() != "" {
		return nil
	}

	namespaceID := j.namespace.GetNamespaceId()

	getAuthKeyReq := domain.GetVcnAuthKeyReq{
		NamespaceId:  namespaceID,
		ReusableOnly: true,
	}

	authKey, err := j.vpnClient.GetClientAuthKey(ctx, getAuthKeyReq)
	if err != nil {
		if !rerrors.Is(err, user_errors.ErrNotFound) {
			return rerrors.Wrap(err, "error getting client auth key from vpn client")
		}
	}

	if authKey.Key != "" {
		j.ctx.SetClientKey(authKey.Key)

		return nil
	}

	issueClientKeyReq := domain.IssueClientKey{
		NamespaceId: namespaceID,
		Reusable:    true,
	}

	clientKey, err := j.vpnClient.IssueClientKey(ctx, issueClientKeyReq)
	if err != nil {
		return rerrors.Wrap(err, "error issuing client key via vpn client")
	}

	j.ctx.SetClientKey(clientKey)

	return nil
}

type localStateReader interface {
	Get() local_state.State
}

type getLoginServerURLJob struct {
	state localStateReader

	ctx loginServerURLAccessor
}

func (j *getLoginServerURLJob) Do(_ context.Context) error {
	if j.ctx.GetLoginServerUrl() != "" {
		return nil
	}

	// TODO For multiple nodes implement different urls.
	loginServerUrl := j.state.Get().Network.Headscale.LoginServerUrl
	if loginServerUrl == "" {
		loginServerUrl = defaultLoginServerUrl
	}

	j.ctx.SetLoginServerUrl(loginServerUrl)

	return nil
}

// prepareSidecarImageJob pulls the VPN sidecar's image on the default/unscoped
// environment's runtime: the sidecar itself is a node-level bootstrap
// container, not tied to any one environment, and PullImage has no suffix
// logic regardless (docs/container_runtimes/interface_design.md).
type prepareSidecarImageJob struct {
	runtimes container_runtime.RuntimeResolver

	req *container.CreateRequest
}

func (j *prepareSidecarImageJob) Do(ctx context.Context) error {
	runtime, err := j.runtimes.Runtime(ctx, "")
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	_, err = runtime.PullImage(ctx, j.req.Image)
	if err != nil {
		return rerrors.Wrap(err, "error pulling image")
	}

	return nil
}

// createSidecarContainerJob mirrors container_steps.Create restricted to
// what the tailscale sidecar needs. Unlike container_steps.Create, it doesn't
// tolerate an existing container of the same name (user_errors.ErrNameIsTaken) or
// clean up volume mounts on rollback - it follows create_smerd.go's/
// copy_to_volume.go's simpler create+Remove pattern instead, consistent with
// how this migration already treats container create/rollback elsewhere.
type createSidecarContainerJob struct {
	nodeClients node_clients.NodeClients
	runtimes    container_runtime.RuntimeResolver
	rootService string

	launchContainer *container.CreateRequest
	containerName   string
	hostname        string

	clientKey clientKeyAccessor
	loginURL  loginServerURLAccessor
	ctx       containerIDAccessor
}

func (j *createSidecarContainerJob) Do(ctx context.Context) error {
	if j.rootService != "" {
		runtime, err := j.runtimes.Runtime(ctx, "")
		if err != nil {
			return rerrors.Wrap(err, "error resolving sidecar container runtime")
		}

		req := &velez_api.ListSmerds_Request{
			Label: map[string]string{labels.VervServiceLabel: j.rootService},
		}

		containers, err := runtime.ListContainers(ctx, req)
		if err != nil {
			return rerrors.Wrap(err, "error listing sidecar parent containers")
		}

		if len(containers) != 1 || containers[0].State != dockerContainerStatusRunning {
			return user_errors.New("A single running service container is required to connect the Tailscale sidecar")
		}

		j.launchContainer.HostConfig.NetworkMode = container.NetworkMode("container:" + containers[0].ID)
	}

	j.launchContainer.Env = append(j.launchContainer.Env,
		"TS_HOSTNAME="+j.hostname,
		"TS_AUTHKEY="+j.clientKey.GetClientKey(),
		"TS_EXTRA_ARGS=--login-server="+j.loginURL.GetLoginServerUrl(),
	)

	dockerClient := j.nodeClients.Docker()

	platform := &v1.Platform{}

	created, err := dockerClient.ContainerCreate(ctx,
		j.launchContainer.Config, j.launchContainer.HostConfig, j.launchContainer.NetworkingConfig,
		// VPN sidecar - node-level, not owned by any single environment.
		platform, j.containerName, "")
	if err != nil {
		return rerrors.Wrap(err, "error creating sidecar container")
	}

	j.ctx.SetContainerId(created.ID)

	return nil
}

func (j *createSidecarContainerJob) Rollback(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return nil
	}

	err := j.nodeClients.Docker().Remove(ctx, containerID)
	if err != nil && !errdefs.IsNotFound(err) {
		return rerrors.Wrapf(err, "error removing sidecar container '%s'", containerID)
	}

	return nil
}

// startSidecarContainerJob depends on the narrow startAPI interface declared
// in copy_to_volume.go rather than client.APIClient directly (see
// docs/jobs_migrations/questions.md #8), for full unit-test coverage.
type startSidecarContainerJob struct {
	dockerAPI startAPI

	ctx containerIDAccessor
}

func (j *startSidecarContainerJob) Do(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return rerrors.Wrap(user_errors.ErrContainerIdMissing)
	}

	err := j.dockerAPI.ContainerStart(ctx, containerID, container.StartOptions{})
	if err != nil {
		return rerrors.Wrap(err, "error starting sidecar container")
	}

	return nil
}

func (j *startSidecarContainerJob) Rollback(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return nil
	}

	err := j.dockerAPI.ContainerStop(ctx, containerID, container.StopOptions{})
	if err != nil {
		return rerrors.Wrapf(err, "error stopping sidecar container '%s'", containerID)
	}

	return nil
}

type addMakoshRecordJob struct {
	sd cluster_clients.ServiceDiscovery

	serviceName string
	hostname    string
}

func (j *addMakoshRecordJob) Do(ctx context.Context) error {
	upsertReq := &makosh_be.UpsertEndpoints_Request{
		Endpoints: []*makosh_be.Endpoint{
			{
				ServiceName: j.serviceName,
				Addrs:       []string{j.hostname},
			},
		},
	}

	_, err := j.sd.UpsertEndpoints(ctx, upsertReq)
	if err != nil {
		return rerrors.Wrap(err, "error during upsertion of makosh endpoints")
	}

	return nil
}
