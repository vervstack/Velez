package jobs

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/evon"
	"go.redsock.ru/rerrors"
	"go.vervstack.ru/matreshka/pkg/matreshka"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/domain/probes"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/utils/configutils"
)

const (
	CreateSmerdAction = "create_smerd"

	// stepHealthcheck names the healthcheck job shared with upgrade_smerd.go's
	// BuildJobs.
	stepHealthcheck = "healthcheck"

	stepPrepareCreateImage = "prepare_image"
	stepPrepareVervConfig  = "prepare_verv_config"

	vervConfigLabelEnabled  = "true"
	vervConfigLabelDisabled = "false"

	dockerContainerStatusRunning = "running"

	nanoCpusPerCore = 1_000_000_000
	bytesPerMiB     = 1024 * 1024

	// dockerSocketPath is bind-mounted into a container only when
	// dockerSocketAccessor.GetAllowDockerSocket() is true - see
	// createContainerJob.Do.
	dockerSocketPath = "/var/run/docker.sock"

	sysboxRuntimeName = "sysbox-runc"
)

// Accessor interfaces the create_smerd jobs need from their TaskContext.
// *velez_api.CreateSmerdTaskPayload satisfies all of them, but any other
// task payload with the same fields could reuse these jobs too.

type smerdRequestAccessor interface {
	GetRequest() *velez_api.CreateSmerd_Request
}

type imageIDAccessor interface {
	GetImageId() string
	SetImageId(imageId string)
}

type containerIDAccessor interface {
	GetContainerId() string
	SetContainerId(cId string)
}

// dockerSocketAccessor is the sole gate for bind-mounting the host's Docker
// socket into a container - see createContainerJob.Do. Its only writer
// anywhere in the codebase is internal/workers/deploy_watcher.go's deploy(),
// which sets it on the CreateSmerdTaskPayload it builds from a persisted
// deployment specification, never from anything a client of the public
// CreateSmerd/CreateDeploy API can influence directly.
type dockerSocketAccessor interface {
	GetAllowDockerSocket() bool
}

// isolationAccessor selects the runtime isolation of the container - set only
// by deploy_watcher.go from a Velez-internal secret, same trust model as
// dockerSocketAccessor.
type isolationAccessor interface {
	GetIsolation() velez_api.ContainerIsolation
}

// createSmerdImageAccessor is what prepare_image needs to persist after
// pulling/inspecting the image - imageMetaAccessor (labels/tags) is declared
// in assemble_config.go and reused here as-is.
type createSmerdImageAccessor interface {
	imageIDAccessor
	imageMetaAccessor
	SetImageExposedPorts(ports []string)
}

type imageExposedPortsAccessor interface {
	GetImageExposedPorts() []string
}

type pathToFilesAccessor interface {
	GetPathToFiles() map[string][]byte
	SetPathToFiles(pathToFiles map[string][]byte)
}

type createSmerdHandler struct {
	nodeClients   node_clients.NodeClients
	configService service.ConfigurationService
	runtimes      container_runtime.RuntimeResolver
	addressBook   service.AddressBook
}

// NewCreateSmerdHandler builds the TaskHandler for the "create_smerd" action.
//
// runtimes resolves the request's environment into the ContainerRuntime that
// serves it - see docs/container_runtimes. It replaces the EnvironmentsProvider
// this handler used to take: the environment -> Docker-suffix resolution moved
// behind the resolver along with the container creation it scopes.
func NewCreateSmerdHandler(
	nodeClients node_clients.NodeClients,
	configService service.ConfigurationService,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &createSmerdHandler{
		nodeClients:   nodeClients,
		configService: configService,
		runtimes:      runtimes,
		addressBook:   addressBook,
	}
}

func (h *createSmerdHandler) Action() string {
	return CreateSmerdAction
}

func (h *createSmerdHandler) NewContext() TaskContext {
	return &velez_api.CreateSmerdTaskPayload{}
}

func (h *createSmerdHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.CreateSmerdTaskPayload)
	if !ok {
		panic("create_smerd: BuildJobs called with mismatched TaskContext type")
	}

	dockerAPI := h.nodeClients.Docker().Client()

	return []NamedJob{
		{
			Name: "prepare_request",
			Job: &prepareSmerdRequestJob{
				req: payload,
			},
		},
		{
			Name: stepPrepareCreateImage,
			Job: &prepareImageJob{
				runtimes: h.runtimes,
				req:      payload,
				ctx:      payload,
			},
		},
		{
			Name: stepFetchConfig,
			Job: &fetchSmerdConfigJob{
				configService: h.configService,
				req:           payload,
				imageMeta:     payload,
				mounts:        payload,
			},
		},
		{
			Name: stepPrepareVervConfig,
			Job: &prepareSmerdVervConfigJob{
				portManager:       h.nodeClients.PortManager(),
				runtimes:          h.runtimes,
				req:               payload,
				imageMeta:         payload,
				imageExposedPorts: payload,
				portReservationId: payload.GetPortReservationId(),
			},
		},
		{
			Name: "create_container",
			Job: &createContainerJob{
				nodeClients: h.nodeClients,
				req:         payload,
				ctx:         payload,
				runtimes:    h.runtimes,
			},
		},
		{
			Name: "copy_to_container",
			Job: &copyToContainerJob{
				dockerAPI: dockerAPI,
				ctx:       payload,
				mounts:    payload,
			},
		},
		{
			Name: stepStartSidecar,
			Job: &startContainerJob{
				dockerAPI:         dockerAPI,
				ctx:               payload,
				portManager:       h.nodeClients.PortManager(),
				req:               payload,
				portReservationId: payload.GetPortReservationId(),
			},
		},
		{
			Name: stepHealthcheck,
			Job: &healthcheckJob{
				dockerAPI: dockerAPI,
				req:       payload,
				ctx:       payload,
			},
		},
		{
			Name: "subscribe_for_config_changes",
			Job: &subscribeSmerdConfigChangesJob{
				configService: h.configService,
				req:           payload,
			},
		},
		{
			Name: stepSyncAddresses,
			Job: &syncAddressesJob{
				addressBook: h.addressBook,
				root:        smerdRootService{req: payload},
			},
		},
	}
}

// prepareSmerdRequestJob mirrors steps.PrepareCreateRequest: fills in the
// defaults every later job assumes are non-nil, and defaults Config to a
// Verv spec named after the request when the caller didn't supply one.
type prepareSmerdRequestJob struct {
	req smerdRequestAccessor
}

func (j *prepareSmerdRequestJob) Do(_ context.Context) error {
	request := j.req.GetRequest()

	if request.GetSettings() == nil {
		request.Settings = &velez_api.Container_Settings{}
	}

	if request.GetHardware() == nil {
		request.Hardware = &velez_api.Container_Hardware{}
	}

	if request.Env == nil {
		request.Env = make(map[string]string)
	}

	if request.Labels == nil {
		request.Labels = make(map[string]string)
	}

	if request.GetVerv() == nil {
		vervSpec := &velez_api.MatreshkaConfigSpec{
			ConfigName: &request.Name,
		}

		request.Verv = vervSpec
	}

	return nil
}

type prepareImageJob struct {
	runtimes container_runtime.RuntimeResolver

	req smerdRequestAccessor
	ctx createSmerdImageAccessor
}

func (j *prepareImageJob) Do(ctx context.Context) error {
	runtime, err := j.runtimes.Runtime(ctx, j.req.GetRequest().GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	imageInfo, err := runtime.PullImage(ctx, j.req.GetRequest().GetImageName())
	if err != nil {
		return rerrors.Wrap(err, "error pulling image")
	}

	j.ctx.SetImageId(imageInfo.ID)

	var imageLabels map[string]string

	var exposedPorts []string

	if imageInfo.Config != nil {
		imageLabels = imageInfo.Config.Labels

		exposedPorts = make([]string, 0, len(imageInfo.Config.ExposedPorts))
		for port := range imageInfo.Config.ExposedPorts {
			exposedPorts = append(exposedPorts, port)
		}
	}

	j.ctx.SetImageLabels(imageLabels)
	j.ctx.SetImageTags(imageInfo.RepoTags)
	j.ctx.SetImageExposedPorts(exposedPorts)

	return nil
}

// fetchSmerdConfigJob mirrors config_steps.fetchConfigStep. Verv and Plain
// are independent fields (not a oneof): once prepare_request has run, Verv
// is always non-nil (defaulted there), and Plain is applied in addition,
// whenever the caller set it. Reuses classifyImage/confType constants from
// assemble_config.go rather than re-deriving fillMeta's image-classification
// rules.
type fetchSmerdConfigJob struct {
	configService service.ConfigurationService

	req       smerdRequestAccessor
	imageMeta imageMetaAccessor
	mounts    pathToFilesAccessor
}

func (j *fetchSmerdConfigJob) Do(ctx context.Context) error {
	request := j.req.GetRequest()

	vervCfg := request.GetVerv()
	if vervCfg != nil {
		err := j.doVerv(ctx, request, vervCfg)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	plainCfg := request.GetPlain()
	if len(plainCfg) > 0 {
		j.doPlain(plainCfg)
	}

	return nil
}

func (j *fetchSmerdConfigJob) doVerv(
	ctx context.Context,
	request *velez_api.CreateSmerd_Request,
	spec *velez_api.MatreshkaConfigSpec,
) error {
	if request.GetIgnoreConfig() {
		return nil
	}

	confType, format, defaultSystemPath := classifyImage(j.imageMeta.GetImageLabels(), j.imageMeta.GetImageTags())
	if spec.ConfigFormat != nil {
		format = spec.GetConfigFormat()
	}

	systemPath := defaultSystemPath
	if spec.SystemPath != nil {
		systemPath = spec.GetSystemPath()
	}

	configName := request.GetName()
	if spec.ConfigName != nil {
		configName = spec.GetConfigName()
	}

	confTypePrefix := toConfTypePrefix(confType)

	configName = configutils.AppendPrefix(confTypePrefix, configName)

	meta := domain.ConfigMeta{
		Name:     configName,
		Version:  spec.ConfigVersion,
		ConfType: confTypePrefix,
		Format:   format,
	}

	if format == velez_api.ConfigFormat_env {
		return j.setEnv(ctx, request, meta)
	}

	return j.getPlain(ctx, meta, systemPath)
}

func (j *fetchSmerdConfigJob) setEnv(
	ctx context.Context,
	request *velez_api.CreateSmerd_Request,
	meta domain.ConfigMeta,
) error {
	envEvon, err := j.configService.GetEnvFromApi(ctx, meta)
	if err != nil {
		if status.Code(err) != codes.NotFound {
			return rerrors.Wrap(err, "error getting matreshka config from matreshka api")
		}
	}

	ns := evon.NodeStorage{}
	ns.AddNode(envEvon)

	for _, n := range ns {
		if n.Value == nil {
			continue
		}

		_, exists := request.GetEnv()[n.Name]
		if exists {
			// caller-supplied env values win over a colliding verv-fetched value.
			continue
		}

		request.Env[n.Name] = fmt.Sprint(n.Value)
	}

	return nil
}

func (j *fetchSmerdConfigJob) getPlain(ctx context.Context, meta domain.ConfigMeta, systemPath string) error {
	if systemPath == "" {
		return nil
	}

	content, err := j.configService.GetPlainFromApi(ctx, meta)
	if err != nil {
		if status.Code(err) != codes.NotFound {
			return rerrors.Wrap(err, "error getting matreshka config from matreshka api")
		}
	}

	j.addMount(systemPath, content)

	return nil
}

func (j *fetchSmerdConfigJob) doPlain(files []*velez_api.FileConfig) {
	for _, f := range files {
		j.addMount(f.GetPath(), f.GetContent())
	}
}

func (j *fetchSmerdConfigJob) addMount(path string, content []byte) {
	mounts := j.mounts.GetPathToFiles()
	if mounts == nil {
		mounts = make(map[string][]byte)
	}

	mounts[path] = content
	j.mounts.SetPathToFiles(mounts)
}

// prepareSmerdVervConfigJob mirrors steps.prepareVervConfig.
type prepareSmerdVervConfigJob struct {
	portManager node_clients.PortManager
	// runtimes resolves the request's environment into the ContainerRuntime
	// that serves it, so ensureNetworks creates any of request's extra
	// networks (Settings.Network) scoped/suffixed to that environment instead
	// of against the raw Docker daemon - see docs/container_runtimes.
	runtimes container_runtime.RuntimeResolver

	req               smerdRequestAccessor
	imageMeta         imageMetaAccessor
	imageExposedPorts imageExposedPortsAccessor

	lockedPorts       []uint32
	portReservationId string
}

func (j *prepareSmerdVervConfigJob) Do(ctx context.Context) error {
	request := j.req.GetRequest()

	if request.GetUseImagePorts() {
		err := j.getPortsFromImage(request)
		if err != nil {
			return rerrors.Wrap(err, "error locking ports")
		}
	}

	err := j.lockPorts(ctx, request)
	if err != nil {
		return rerrors.Wrap(err, "error locking ports")
	}

	if !request.GetIgnoreConfig() {
		request.Env[matreshka.VervName] = request.GetName()
	}

	j.applyLabels(request)

	err = j.ensureNetworks(ctx, request)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *prepareSmerdVervConfigJob) Rollback(_ context.Context) error {
	if len(j.lockedPorts) == 0 {
		return nil
	}

	if j.portReservationId == "" {
		j.portManager.UnlockPorts(j.lockedPorts)

		return nil
	}

	request := j.req.GetRequest()
	reservation := newPortReservation(request.GetEnvironment(), request.GetName(), j.portReservationId)

	for _, port := range j.lockedPorts {
		if !j.portManager.FinishReservedPort(reservation, port, false) {
			j.portManager.UnlockPorts([]uint32{port})
		}
	}

	return nil
}

func (j *prepareSmerdVervConfigJob) applyLabels(request *velez_api.CreateSmerd_Request) {
	for name, val := range j.imageMeta.GetImageLabels() {
		if request.GetIgnoreConfig() && name == labels.MatreshkaConfigLabel && val == vervConfigLabelEnabled {
			val = vervConfigLabelDisabled
		}

		request.Labels[name] = val
	}

	if request.GetLabels()[labels.ComposeGroupLabel] == "" {
		request.Labels[labels.ComposeGroupLabel] = request.GetName()
	}

	if request.GetAutoUpgrade() {
		request.Labels[labels.AutoUpgrade] = vervConfigLabelEnabled
	}

	if request.GetRepo() != "" {
		request.Labels[labels.RepoLabel] = request.GetRepo()
	}
}

func (j *prepareSmerdVervConfigJob) ensureNetworks(ctx context.Context, request *velez_api.CreateSmerd_Request) error {
	if len(request.GetSettings().GetNetwork()) == 0 {
		return nil
	}

	containerRuntime, err := j.runtimes.Runtime(ctx, request.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	for _, n := range request.GetSettings().GetNetwork() {
		err = containerRuntime.CreateNetwork(ctx, n.GetNetworkName())
		if err != nil {
			return rerrors.Wrapf(err, "error creating network: %s", n.GetNetworkName())
		}
	}

	return nil
}

func (j *prepareSmerdVervConfigJob) getPortsFromImage(request *velez_api.CreateSmerd_Request) error {
	portsFromReq := map[uint32]*velez_api.Port{}
	for _, port := range request.GetSettings().GetPorts() {
		portsFromReq[port.GetServicePortNumber()] = port
	}

	for _, portProtoc := range j.imageExposedPorts.GetImageExposedPorts() {
		portParts := strings.Split(portProtoc, "/")

		portVal, err := strconv.ParseUint(portParts[0], 10, 32)
		if err != nil {
			return rerrors.Wrap(err, "error parsing port")
		}

		_, ok := portsFromReq[uint32(portVal)]
		if ok {
			continue
		}

		portBind := &velez_api.Port{
			ServicePortNumber: uint32(portVal),
			Protocol:          velez_api.Port_Protocol(velez_api.Port_Protocol_value[portParts[1]]),
		}

		request.Settings.Ports = append(request.Settings.Ports, portBind)
		portsFromReq[uint32(portVal)] = portBind
	}

	return nil
}

func (j *prepareSmerdVervConfigJob) lockPorts(ctx context.Context, request *velez_api.CreateSmerd_Request) (err error) {
	j.lockedPorts = make([]uint32, 0, len(request.GetSettings().GetPorts()))

	// Ports come from one pool shared by every environment - there are no
	// per-environment ranges. Tagging each allocation with its environment is
	// what makes a cross-environment collision detectable (and its error
	// message name the culprit).
	environment := request.GetEnvironment()
	reservation := newPortReservation(environment, request.GetName(), j.portReservationId)

	for _, imagePort := range request.GetSettings().GetPorts() {
		if imagePort.ExposedTo == nil {
			var port uint32

			port, err = j.portManager.GetPortForEnvironment(ctx, environment)
			imagePort.ExposedTo = &port
		} else {
			hasReservation := j.portReservationId != "" && j.portManager.TakeReservedPort(reservation, imagePort.GetExposedTo())
			if !hasReservation && !j.portManager.UnHoldPort(imagePort.GetExposedTo()) {
				err = lockSmerdExplicitPort(j.portManager, request, imagePort.GetExposedTo())
			}
		}

		if err != nil {
			return portSelectionError(err, imagePort.GetExposedTo())
		}

		j.lockedPorts = append(j.lockedPorts, imagePort.GetExposedTo())
	}

	return nil
}

func lockSmerdExplicitPort(
	portManager node_clients.PortManager, request *velez_api.CreateSmerd_Request, port uint32,
) error {
	environment := request.GetEnvironment()

	var err error

	isLegacyHaproxy := request.GetLabels()[labels.HaproxyInstanceLabel] != "" &&
		request.GetLabels()[labels.HaproxyPortReservationLabel] == ""

	if isWebServerSmerd(request) || isLegacyHaproxy {
		err = portManager.LockExplicitPortForEnvironment(environment, port)
	} else {
		err = portManager.LockPortForEnvironment(environment, port)
	}

	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func isWebServerSmerd(request *velez_api.CreateSmerd_Request) bool {
	name := request.GetLabels()[labels.WebServerInstanceLabel]

	return name != "" && request.GetLabels()[labels.VervServiceLabel] == name
}

// copyToContainerJob mirrors container_steps.CopyToContainer.
type copyToContainerJob struct {
	dockerAPI client.APIClient

	ctx    containerIDAccessor
	mounts pathToFilesAccessor
}

func (j *copyToContainerJob) Do(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()

	for path, content := range j.mounts.GetPathToFiles() {
		if content == nil {
			continue
		}

		if containerID == "" {
			return rerrors.Wrap(user_errors.ErrContainerIdMissing)
		}

		err := dockerutils.WriteToContainer(ctx, j.dockerAPI, containerID, path, content)
		if err != nil {
			return rerrors.Wrap(err, "error copying to container")
		}
	}

	return nil
}

// subscribeSmerdConfigChangesJob mirrors config_steps.SubscribeForConfigChanges:
// a failed subscription is logged, not fatal to the task, same as the
// original step.
type subscribeSmerdConfigChangesJob struct {
	configService service.ConfigurationService
	req           smerdRequestAccessor
}

func (j *subscribeSmerdConfigChangesJob) Do(_ context.Context) error {
	name := j.req.GetRequest().GetName()

	err := j.configService.SubscribeOnChanges(name)
	if err != nil {
		log.Error().Err(rerrors.Wrap(err, "error handling subscription on service with name: "+name)).Send()
	}

	return nil
}

type createContainerJob struct {
	imageEnvKeys          *[]string
	isEnvManaged          *bool
	preserveMemberNetwork bool
	nodeClients           node_clients.NodeClients

	req smerdRequestAccessor
	ctx containerIDAccessor

	// runtimes resolves the request's environment NAME into the
	// ContainerRuntime serving it, at run time. The resolved runtime owns the
	// environment's Docker suffix - both the labels.SuffixLabel it stamps and
	// the container name it derives - so this job never handles a suffix
	// itself. See docs/container_runtimes.
	runtimes container_runtime.RuntimeResolver
}

func (j *createContainerJob) Do(ctx context.Context) error {
	req := j.req.GetRequest()

	containerRuntime, err := j.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	containerLabels := make(map[string]string, len(req.GetLabels()))
	maps.Copy(containerLabels, req.GetLabels())

	err = probes.Pack(containerLabels, req.GetLivenessProbe(), req.GetReadinessProbe())
	if err != nil {
		return rerrors.Wrap(err)
	}

	portBindings := parser.FromPorts(req.GetSettings())

	cfg := &container.Config{
		Image:        req.GetImageName(),
		Hostname:     req.GetName(),
		Cmd:          parser.FromCommand(req.Command),
		Healthcheck:  parser.FromHealthcheck(req.GetHealthcheck()),
		Env:          parser.FromDockerEnv(req.GetEnv()),
		Labels:       containerLabels,
		ExposedPorts: parser.ToExposedPorts(portBindings),
	}

	j.removeUndesiredImageEnv(cfg, req.GetEnv())

	mounts := parser.FromVolume(req.GetSettings())

	mounts = append(mounts, parser.FromBindMount(req.GetSettings())...)

	// Internal-only seam: AllowDockerSocket lives on CreateSmerdTaskPayload
	// (and, identically, on UpgradeSmerdTaskPayload), never on this public
	// CreateSmerd.Request, and is set only by
	// internal/workers/deploy_watcher.go after it finds a server-written
	// secrets.Store marker for this exact deploy - see dockerSocketAccessor.
	// No public API (CreateSmerd, CreateDeploy, vervonomicon) can set this
	// for an arbitrary image. This job is also reused, via
	// renamingCreateContainerJob, by upgrade_smerd.go's blue-green swap, so a
	// github_runner (or any future grantee) upgrade keeps its docker-socket
	// bind-mount too - both payload types satisfy dockerSocketAccessor.
	withSocketGrant, isSocketAccessor := j.ctx.(dockerSocketAccessor)
	isSocketGranted := isSocketAccessor && withSocketGrant.GetAllowDockerSocket()

	mounts = mountsWithDockerSocket(mounts, isSocketGranted)

	restartPolicy := parser.FromRestart(req.GetRestart())
	// Keep the legacy restart-policy mapping for other services.
	if isWebServerSmerd(req) {
		restartPolicy = container.RestartPolicy{Name: container.RestartPolicyAlways}
	}

	hardware := req.GetHardware()
	hostCfg := &container.HostConfig{
		PortBindings:  portBindings,
		Mounts:        mounts,
		RestartPolicy: restartPolicy,
		Resources: container.Resources{
			NanoCPUs: int64(float64(hardware.GetCpu()) * nanoCpusPerCore),
			Memory:   int64(hardware.GetRamMb()) * bytesPerMiB,
		},
	}
	parser.ApplyElevatedAccess(hostCfg, req.GetSettings().GetElevatedAccess())

	withIsolation, isIsolated := j.ctx.(isolationAccessor)
	if isIsolated {
		switch withIsolation.GetIsolation() {
		case velez_api.ContainerIsolation_CONTAINER_ISOLATION_SYSBOX:
			hostCfg.Runtime = sysboxRuntimeName
		case velez_api.ContainerIsolation_CONTAINER_ISOLATION_PRIVILEGED:
			hostCfg.Privileged = true
		case velez_api.ContainerIsolation_CONTAINER_ISOLATION_UNSPECIFIED:
		}
	}

	netCfg := &network.NetworkingConfig{}
	if len(req.GetSettings().GetPorts()) != 0 {
		netCfg.EndpointsConfig = make(map[string]*network.EndpointSettings)
		// required in order to expose ports on some platforms (e.g. orbs)
		netCfg.EndpointsConfig["bridge"] = &network.EndpointSettings{}
	}

	dockerClient := j.nodeClients.Docker()

	networkOwner := req.GetLabels()[labels.HaproxyNetworkOwnerLabel]
	networkIds := req.GetLabels()[labels.HaproxyNetworkIdsLabel]

	if networkOwner != "" {
		instanceName := req.GetLabels()[labels.HaproxyInstanceLabel]

		sidecar, inspectErr := inspectHaproxySidecar(ctx, j.runtimes, networkOwner, instanceName)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		err = connectHaproxyDefaultNetwork(ctx, containerRuntime, dockerClient.Client(), sidecar, req.GetName())
		if err != nil {
			return rerrors.Wrap(err)
		}

		err = connectHaproxyBackendNetworks(ctx, dockerClient.Client(), sidecar.ID, networkIds)
		if err != nil {
			return rerrors.Wrap(err)
		}

		hostCfg.NetworkMode = container.NetworkMode(networkModeOfPrefix + sidecar.ID)
		hostCfg.PortBindings = nil
		cfg.Hostname = ""
		cfg.ExposedPorts = nil
		netCfg = nil
	}

	if j.preserveMemberNetwork {
		mode, modeErr := j.oldMemberNetworkMode(ctx, containerRuntime)
		if modeErr != nil {
			return rerrors.Wrap(modeErr)
		}

		if mode.IsContainer() {
			hostCfg.NetworkMode = mode
			hostCfg.PortBindings = nil
			cfg.Hostname = ""
			cfg.ExposedPorts = nil
			netCfg = nil
		}
	}

	configWrapper := &container_runtime.ContainerConfig{Config: cfg}
	hostConfigWrapper := &container_runtime.HostConfig{HostConfig: hostCfg}
	netConfigWrapper := &container_runtime.NetworkingConfig{NetworkingConfig: netCfg}
	platform := &v1.Platform{}

	createReq := container_runtime.ContainerCreateRequest{
		Config:           configWrapper,
		HostConfig:       hostConfigWrapper,
		NetworkingConfig: netConfigWrapper,
		Platform:         platform,
		ContainerName:    req.GetName(),
	}

	created, err := containerRuntime.ContainerCreate(ctx, createReq)
	if err != nil {
		return rerrors.Wrap(dockerPublishError(err), "error creating container")
	}

	containerInfo, err := dockerClient.Client().ContainerInspect(ctx, created.ID)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting container by id")
	}

	j.ctx.SetContainerId(containerInfo.ID)

	if networkOwner == "" && !hostCfg.NetworkMode.IsContainer() {
		err = j.connectNetworks(ctx, containerRuntime, req, created.ID)
		if err != nil {
			return rerrors.Wrap(err)
		}

		err = connectHaproxyBackendNetworks(ctx, dockerClient.Client(), created.ID, networkIds)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}

func (j *createContainerJob) Rollback(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return nil
	}

	containerRuntime, err := j.runtimes.Runtime(ctx, j.req.GetRequest().GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	err = containerRuntime.Remove(ctx, containerID)
	if err != nil && !errdefs.IsNotFound(err) {
		return rerrors.Wrapf(err, "error removing container '%s'", containerID)
	}

	return nil
}

func (j *createContainerJob) removeUndesiredImageEnv(cfg *container.Config, desired map[string]string) {
	if j.isEnvManaged == nil || !*j.isEnvManaged || j.imageEnvKeys == nil {
		return
	}

	for _, key := range *j.imageEnvKeys {
		if _, isDesired := desired[key]; !isDesired {
			cfg.Env = append(cfg.Env, key)
		}
	}
}

func (j *createContainerJob) oldMemberNetworkMode(
	ctx context.Context, runtime container_runtime.ContainerRuntime,
) (container.NetworkMode, error) {
	old, ok := j.ctx.(oldContainerIDAccessor)
	if !ok || old.GetOldContainerId() == "" {
		return "", nil
	}

	oldInfo, found, err := runtime.Inspect(ctx, old.GetOldContainerId())
	if err != nil {
		return "", rerrors.Wrap(err, "error inspecting existing network namespace")
	}

	if !found || oldInfo.HostConfig == nil {
		return "", nil
	}

	return oldInfo.HostConfig.NetworkMode, nil
}

// dockerSocketMount bind-mounts the host's Docker socket into a
// github_runner container - see createContainerJob.Do's dockerSocketAccessor
// gate for why this is the one case that gets it.
func dockerSocketMount() mount.Mount {
	return mount.Mount{
		Type:   mount.TypeBind,
		Source: dockerSocketPath,
		Target: dockerSocketPath,
	}
}

// mountsWithDockerSocket appends the socket grant unless a mount already
// targets the socket path: an upgrade captures the old container's bind
// mounts, which include the socket the previous grant added.
func mountsWithDockerSocket(mounts []mount.Mount, isGranted bool) []mount.Mount {
	if !isGranted {
		return mounts
	}

	for _, m := range mounts {
		if m.Target == dockerSocketPath {
			return mounts
		}
	}

	return append(mounts, dockerSocketMount())
}

func (j *createContainerJob) connectNetworks(
	ctx context.Context,
	containerRuntime container_runtime.ContainerRuntime,
	req *velez_api.CreateSmerd_Request,
	containerID string,
) error {
	bind := vervonomicon.EnvironmentNetworkBind(req)
	if bind != nil {
		err := containerRuntime.CreateNetwork(ctx, env.VervNetwork)
		if err != nil {
			return rerrors.Wrap(err, "error creating environment network")
		}

		vervConnectReq := container_runtime.ConnectToNetworkRequest{
			ContainerID: containerID,
			NetworkName: bind.GetNetworkName(),
			Aliases:     bind.GetAliases(),
		}

		err = containerRuntime.ConnectToNetwork(ctx, vervConnectReq)
		if err != nil {
			return rerrors.Wrap(err, "error connecting container to environment network")
		}
	}

	for _, n := range req.GetSettings().GetNetwork() {
		if n.GetNetworkName() == env.VervNetwork {
			continue
		}

		connectReq := container_runtime.ConnectToNetworkRequest{
			ContainerID: containerID,
			NetworkName: n.GetNetworkName(),
			Aliases:     n.GetAliases(),
		}

		err := containerRuntime.ConnectToNetwork(ctx, connectReq)
		if err != nil {
			return rerrors.Wrap(err, "error connecting container to network")
		}
	}

	return nil
}

type startContainerJob struct {
	dockerAPI client.APIClient

	ctx               containerIDAccessor
	req               smerdRequestAccessor
	portManager       node_clients.PortManager
	portReservationId string
}

func (j *startContainerJob) Do(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return rerrors.Wrap(user_errors.ErrContainerIdMissing)
	}

	err := j.dockerAPI.ContainerStart(ctx, containerID, container.StartOptions{})
	if err != nil {
		return rerrors.Wrap(dockerPublishError(err), "error starting container")
	}

	if j.portReservationId != "" {
		request := j.req.GetRequest()
		reservation := newPortReservation(request.GetEnvironment(), request.GetName(), j.portReservationId)

		for _, port := range request.GetSettings().GetPorts() {
			j.portManager.FinishReservedPort(reservation, port.GetExposedTo(), true)
		}
	}

	return nil
}

func (j *startContainerJob) Rollback(ctx context.Context) error {
	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return nil
	}

	err := j.dockerAPI.ContainerStop(ctx, containerID, container.StopOptions{})
	if err != nil {
		return rerrors.Wrapf(err, "error stopping container '%s'", containerID)
	}

	return nil
}

type healthcheckJob struct {
	dockerAPI client.APIClient

	req smerdRequestAccessor
	ctx containerIDAccessor
}

func (j *healthcheckJob) Do(ctx context.Context) error {
	healthcheck := j.req.GetRequest().GetHealthcheck()
	if healthcheck == nil {
		return nil
	}

	containerID := j.ctx.GetContainerId()
	if containerID == "" {
		return rerrors.Wrap(user_errors.ErrContainerNotCreated)
	}

	waitsForHealthy := len(healthcheck.GetExec()) > 0 || healthcheck.GetCommand() != ""

	for range healthcheck.GetRetries() {
		select {
		case <-ctx.Done():
			return rerrors.Wrap(ctx.Err(), "healthcheck context done")
		case <-time.After(time.Duration(healthcheck.GetIntervalSecond()) * time.Second):
		}

		cont, err := j.dockerAPI.ContainerInspect(ctx, containerID)
		if err != nil {
			return rerrors.Wrap(err, "error during healthcheck")
		}

		if isContainerReady(cont.State, waitsForHealthy) {
			return nil
		}
	}

	return rerrors.Wrap(user_errors.ErrHealthcheckRetriesExhausted)
}

func isContainerReady(state *container.State, waitsForHealthy bool) bool {
	if state == nil {
		return false
	}

	if waitsForHealthy {
		return state.Health != nil && state.Health.Status == container.Healthy
	}

	return state.Status == dockerContainerStatusRunning
}
