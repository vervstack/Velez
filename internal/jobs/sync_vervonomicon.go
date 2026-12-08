package jobs

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/evon"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/network_owner"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	SyncVervonomiconAction = "sync_vervonomicon"
)

var (
	errVervonomiconMissing      = rerrors.New("stored vervonomicon not found; build and store one before syncing")
	errVervonomiconImageMissing = rerrors.New("stored vervonomicon has no app image")
	errSyncContainerMissing     = rerrors.New("app container not found")
	errSyncNotPrimary           = rerrors.New("sync target is not the primary app container")
	errSyncNetworkHost          = rerrors.New("cannot recreate an app container that hosts another container's " +
		"network namespace")
	errSyncSharedNetworkPorts = rerrors.New("cannot change published ports on a shared network namespace member")
	errSyncVervVariableUpdate = rerrors.New(
		"requested env value differs from its matreshka variable; update matreshka first",
	)
)

type VervonomiconProvider interface {
	Vervonomicons() storage.VervonomiconStorage
}

type SyncVervonomiconPayload struct {
	ServiceName         string                             `json:"service_name"`
	DependencyProtocols map[string]string                  `json:"dependency_protocols,omitempty"`
	Upgrade             *velez_api.UpgradeSmerdTaskPayload `json:"upgrade"`
	IsForced            bool                               `json:"is_forced,omitempty"`
	IsNoop              bool                               `json:"is_noop,omitempty"`
	IsEnvManaged        bool                               `json:"is_env_managed,omitempty"`
	ImageEnvKeys        []string                           `json:"image_env_keys,omitempty"`
	ConfigName          string                             `json:"config_name,omitempty"`
	VcnAuthKey          string                             `json:"vcn_auth_key,omitempty"`
	VcnSidecarName      string                             `json:"vcn_sidecar_name,omitempty"`
	RemovedNetwork      string                             `json:"removed_network,omitempty"`
}

type syncVervonomiconHandler struct {
	storage  VervonomiconProvider
	runtimes container_runtime.RuntimeResolver
	upgrade  *upgradeSmerdHandler
	connect  *connectServiceToVpnHandler
}

func NewSyncVervonomiconHandler(
	storage VervonomiconProvider, runtimes container_runtime.RuntimeResolver, upgrade TaskHandler, connect ...TaskHandler,
) TaskHandler {
	original, ok := upgrade.(*upgradeSmerdHandler)
	if !ok {
		panic("sync_vervonomicon: invalid upgrade handler")
	}

	base := *original

	var vcn *connectServiceToVpnHandler

	if len(connect) > 0 {
		var valid bool

		vcn, valid = connect[0].(*connectServiceToVpnHandler)

		if !valid {
			panic("sync_vervonomicon: invalid connect handler")
		}
	}

	return &syncVervonomiconHandler{storage: storage, runtimes: runtimes, upgrade: &base, connect: vcn}
}

func (h *syncVervonomiconHandler) Action() string { return SyncVervonomiconAction }
func (h *syncVervonomiconHandler) NewContext() TaskContext {
	req := &velez_api.UpgradeSmerd_Request{}

	return &SyncVervonomiconPayload{Upgrade: &velez_api.UpgradeSmerdTaskPayload{UpgradeRequest: req}}
}
func (h *syncVervonomiconHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*SyncVervonomiconPayload)
	if !ok {
		panic("sync_vervonomicon: mismatched task context")
	}

	if p.Upgrade == nil {
		p.Upgrade = &velez_api.UpgradeSmerdTaskPayload{}
	}

	if p.Upgrade.GetUpgradeRequest() == nil {
		p.Upgrade.UpgradeRequest = &velez_api.UpgradeSmerd_Request{}
	}

	p.Upgrade.IsSidecarsSkipped = true

	diff := &diffVervonomiconJob{
		storage: h.storage, runtimes: h.runtimes, configService: h.upgrade.configService, payload: p,
	}
	upgradeJobs := h.upgrade.BuildJobs(p.Upgrade)

	extraJobs := 4

	jobs := make([]NamedJob, 0, len(upgradeJobs)+extraJobs)

	validateSidecars := &syncSidecarsJob{storage: h.storage, runtimes: h.runtimes,
		configService: h.upgrade.configService, payload: p, connect: h.connect, isValidateOnly: true}

	jobs = append(jobs, NamedJob{Name: "validate_sidecars", Job: validateSidecars})
	jobs = append(jobs, NamedJob{Name: "diff_vervonomicon", Job: diff})

	for _, upgradeJob := range upgradeJobs {
		if prepare, ok := upgradeJob.Job.(*prepareUpgradeImageJob); ok {
			prepare.imageEnvKeys = &p.ImageEnvKeys
		}

		if upgradeJob.Name == stepCreateFinalContainer {
			create, ok := upgradeJob.Job.(*renamingCreateContainerJob)
			if !ok {
				panic("sync_vervonomicon: invalid create job")
			}

			create.imageEnvKeys = &p.ImageEnvKeys
			create.isEnvManaged = &p.IsEnvManaged
		}

		if upgradeJob.Name == stepFetchConfig {
			upgradeJob.Job = &descriptorEnvJob{
				storage: h.storage, configService: h.upgrade.configService, payload: p, legacy: upgradeJob.Job,
			}
		}

		jobs = append(jobs, NamedJob{Name: upgradeJob.Name, Job: &syncUpgradeJob{payload: p, inner: upgradeJob.Job}})
		if upgradeJob.Name == stepPrepareVervConfig {
			env := &descriptorEnvJob{storage: h.storage, configService: h.upgrade.configService, payload: p, isFinal: true}

			jobs = append(jobs, NamedJob{Name: "apply_descriptor_env", Job: &syncUpgradeJob{payload: p, inner: env}})
		}
	}

	networks := &syncNetworksJob{storage: h.storage, runtimes: h.runtimes, payload: p}

	jobs = append(jobs, NamedJob{Name: "sync_networks", Job: networks})

	sidecars := &syncSidecarsJob{storage: h.storage, runtimes: h.runtimes,
		configService: h.upgrade.configService, payload: p, connect: h.connect}

	jobs = append(jobs, NamedJob{Name: "sync_sidecars", Job: sidecars})

	dependencies := &syncDependenciesJob{storage: h.storage, payload: p}

	jobs = append(jobs, NamedJob{Name: "sync_dependencies", Job: dependencies})

	return jobs
}

type diffVervonomiconJob struct {
	storage       VervonomiconProvider
	runtimes      container_runtime.RuntimeResolver
	configService service.ConfigurationService
	payload       *SyncVervonomiconPayload
}

func (j *diffVervonomiconJob) Do(ctx context.Context) error {
	p := j.payload

	files, err := j.storage.Vervonomicons().Get(ctx, p.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return rerrors.Wrap(errVervonomiconMissing)
	}

	req := p.Upgrade.GetUpgradeRequest()

	descriptor, err := vervonomicon.MergeEnvironment(files, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	image := descriptor.Deployment.App.Image
	if image == "" {
		return rerrors.Wrap(errVervonomiconImageMissing)
	}

	runtime, err := j.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving container runtime")
	}

	info, found, err := runtime.Inspect(ctx, req.GetName())
	if err != nil {
		return rerrors.Wrap(err, "error inspecting app container")
	}

	if !found || info.Config == nil {
		return rerrors.Wrap(errSyncContainerMissing)
	}

	p.ConfigName = vervonomicon.MatreshkaConfigName(p.ServiceName, info.Config.Image, info.Config.Labels)

	isPrimary, err := isPrimaryAppContainer(ctx, runtime, p.ServiceName, info.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !isPrimary {
		return rerrors.Wrap(errSyncNotPrimary)
	}

	err = j.migrateEnv(ctx, files, &descriptor, info.Config.Env)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.adoptHaproxyNetworks(ctx, runtime, info)
	if err != nil {
		return rerrors.Wrap(err)
	}

	req.Image = image
	p.IsEnvManaged = true

	isEnvChanged, err := j.planEnv(ctx, *descriptor.Deployment.Env, info.Config.Env)
	if err != nil {
		return rerrors.Wrap(err)
	}

	isPortsChanged, err := j.planPorts(descriptor.Deployment.Published, info, isEnvChanged)
	if err != nil {
		return rerrors.Wrap(err)
	}

	isLabelsChanged := false
	provider, ok := j.storage.(dependencyStorageProvider)

	if ok && !provider.IsStatefull() {
		actual := vervonomicon.DependenciesFromLabel(info.Config.Labels[labels.DependsOnLabel])
		plan := planDependencySync(descriptor.Deployment.Dependencies, actual)

		isLabelsChanged = len(plan.toAdd) != 0 || len(plan.toRemove) != 0

		if isLabelsChanged {
			if p.Upgrade.ExtraLabels == nil {
				p.Upgrade.ExtraLabels = make(map[string]string)
			}

			names := normalizedDependencies(descriptor.Deployment.Dependencies)

			p.Upgrade.ExtraLabels[labels.DependsOnLabel] = strings.Join(names, ",")
		}
	}

	p.IsNoop = !imageSyncNeeded(image, info.Config.Image, p.IsForced) &&
		!isEnvChanged && !isPortsChanged && !isLabelsChanged

	if p.IsNoop {
		return nil
	}

	if descriptor.Deployment.Published == nil {
		_, err = vervonomicon.PublishedPortsFromInspect(info)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	containers, err := runtime.ListAllContainers(ctx, listAllContainersLimitNone)
	if err != nil {
		return rerrors.Wrap(err, "error listing network namespace owners")
	}

	if len(network_owner.SidecarsOf(containers, info.ID)) != 0 {
		return rerrors.Wrap(errSyncNetworkHost)
	}

	return nil
}

func (j *diffVervonomiconJob) migrateEnv(
	ctx context.Context, files map[string][]byte, descriptor *verv.Descriptor, actual []string,
) error {
	if descriptor.Deployment.Env != nil {
		return nil
	}

	p := j.payload

	variables, err := readVervonomiconVariables(ctx, j.configService, p.ConfigName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	env := vervonomicon.EnvFromInspect(actual, variables)
	applyDesiredEnvChanges(env, p.Upgrade.GetExtraEnv(), p.Upgrade.GetRemovedEnv())

	files, err = vervonomicon.WithEnv(files, p.Upgrade.GetUpgradeRequest().GetEnvironment(), env)
	if err != nil {
		return rerrors.Wrap(err, "error migrating descriptor env")
	}

	err = j.storage.Vervonomicons().Put(ctx, p.ServiceName, files)
	if err != nil {
		return rerrors.Wrap(err, "error storing migrated descriptor env")
	}

	descriptor.Deployment.Env = &env

	return nil
}

func (j *diffVervonomiconJob) planEnv(
	ctx context.Context, desired map[string]verv.EnvEntry, actual []string,
) (bool, error) {
	p := j.payload

	variables, err := loadVervonomiconVariables(ctx, j.configService, p.ConfigName, desired)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	for key, value := range p.Upgrade.GetExtraEnv() {
		entry, found := desired[key]
		if !found || entry.VervVariable == nil {
			continue
		}

		resolved, exists := variables[*entry.VervVariable]
		if exists && resolved != value {
			return false, rerrors.Wrapf(errSyncVervVariableUpdate, "env %q", key)
		}
	}

	_, changed, err := planEnvSync(desired, actual, variables)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	return changed, nil
}

func (j *diffVervonomiconJob) planPorts(
	desired *[]verv.PublishedPort, info container.InspectResponse, isEnvChanged bool,
) (bool, error) {
	if desired == nil {
		return false, nil
	}

	ports, err := publishedPortsToApi(*desired)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	actual, err := vervonomicon.PublishedPortsFromInspect(info)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if isEnvChanged && len(actual) != 0 {
		j.payload.Upgrade.StopOldFirst = true
	}

	changed := planPortsSync(*desired, actual)
	if !changed {
		return false, nil
	}

	if info.HostConfig != nil && info.HostConfig.NetworkMode.IsContainer() {
		return false, rerrors.Wrap(errSyncSharedNetworkPorts)
	}

	j.payload.Upgrade.PortsOverride = &velez_api.UpgradeSmerdTaskPayload_PortsOverride{Ports: ports}
	j.payload.Upgrade.StopOldFirst = true

	return true, nil
}

type syncUpgradeJob struct {
	payload *SyncVervonomiconPayload
	inner   Job
}

func (j *syncUpgradeJob) Do(ctx context.Context) error {
	if j.payload.IsNoop {
		return nil
	}

	if pause, ok := j.inner.(*pauseOldContainerJob); ok {
		pause.stopOldFirst = j.payload.Upgrade.GetStopOldFirst()
	}

	err := j.inner.Do(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if _, ok := j.inner.(*prepareUpgradeVervConfigJob); ok {
		if value, found := j.payload.Upgrade.GetExtraLabels()[labels.DependsOnLabel]; found {
			j.payload.Upgrade.GetRequest().Labels[labels.DependsOnLabel] = value
		}
	}

	return nil
}

func loadVervonomiconVariables(
	ctx context.Context, configService service.ConfigurationService, name string, desired map[string]verv.EnvEntry,
) (map[string]string, error) {
	variables := make(map[string]string)
	isNeeded := false

	for _, entry := range desired {
		if entry.VervVariable != nil {
			isNeeded = true

			break
		}
	}

	if !isNeeded {
		return variables, nil
	}

	return readVervonomiconVariables(ctx, configService, name)
}

func readVervonomiconVariables(
	ctx context.Context, configService service.ConfigurationService, name string,
) (map[string]string, error) {
	variables := make(map[string]string)
	if configService == nil {
		return variables, nil
	}

	meta := domain.ConfigMeta{Name: name}

	root, err := configService.GetEnvFromApi(ctx, meta)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading matreshka variables")
	}

	if root != nil {
		nodes := evon.NodeStorage{}
		nodes.AddNode(root)

		for _, node := range nodes {
			if node.Value != nil {
				variables[node.Name] = fmt.Sprint(node.Value)
			}
		}
	}

	return variables, nil
}

type descriptorEnvJob struct {
	storage       VervonomiconProvider
	configService service.ConfigurationService
	payload       *SyncVervonomiconPayload
	legacy        Job
	isFinal       bool
}

func (j *descriptorEnvJob) Do(ctx context.Context) error {
	files, err := j.storage.Vervonomicons().Get(ctx, j.payload.ServiceName)
	if err != nil {
		return rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	descriptor, err := vervonomicon.MergeEnvironment(files, j.payload.Upgrade.GetUpgradeRequest().GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error parsing stored vervonomicon")
	}

	if descriptor.Deployment.Env == nil {
		if j.isFinal {
			return nil
		}

		err = j.legacy.Do(ctx)
		if err != nil {
			return rerrors.Wrap(err)
		}

		return nil
	}

	variables, err := loadVervonomiconVariables(ctx, j.configService, j.payload.ConfigName, *descriptor.Deployment.Env)
	if err != nil {
		return rerrors.Wrap(err)
	}

	env, _, err := planEnvSync(*descriptor.Deployment.Env, nil, variables)
	if err != nil {
		return rerrors.Wrap(err)
	}

	request := j.payload.Upgrade.GetRequest()

	request.Name = j.payload.Upgrade.GetUpgradeRequest().GetName()
	request.Env = env

	return nil
}
func (j *syncUpgradeJob) Rollback(ctx context.Context) error {
	if j.payload.IsNoop {
		return nil
	}

	job, ok := j.inner.(RollbackableJob)
	if !ok {
		return nil
	}

	err := job.Rollback(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
func (j *syncUpgradeJob) OnFailure() {
	job, ok := j.inner.(FailureAwareJob)
	if ok {
		job.OnFailure()
	}
}

// PrepareVervonomiconSync stores the desired image before returning a sync payload.
// A nil payload means that the service has no stored descriptor and must use the legacy path.
func PrepareVervonomiconSync(
	ctx context.Context, provider VervonomiconProvider, runtimes container_runtime.RuntimeResolver,
	upgrade *velez_api.UpgradeSmerdTaskPayload, isForced, isImageChanged bool,
) (*SyncVervonomiconPayload, error) {
	req := upgrade.GetUpgradeRequest()

	runtime, err := runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	info, found, err := runtime.Inspect(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err, "error inspecting app container")
	}

	if !found || info.Config == nil {
		return nil, nil
	}

	if info.Config.Labels[labels.Sidecar] == strconv.FormatBool(true) {
		return nil, nil
	}

	serviceName := labels.ServiceName(info.Config.Labels, []string{info.Name})

	isPrimary, err := isPrimaryAppContainer(ctx, runtime, serviceName, info.ID)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !isPrimary {
		return nil, nil
	}

	files, err := provider.Vervonomicons().Get(ctx, serviceName)
	if err != nil {
		return nil, rerrors.Wrap(err, "error reading stored vervonomicon")
	}

	if files == nil {
		return nil, nil
	}

	isChanged := false

	if isImageChanged && req.GetImage() != "" {
		files, err = vervonomicon.WithImage(files, req.GetEnvironment(), req.GetImage())
		if err != nil {
			return nil, rerrors.Wrap(err, "error updating desired image")
		}

		isChanged = true
	}

	if len(upgrade.GetExtraEnv()) != 0 || len(upgrade.GetRemovedEnv()) != 0 {
		descriptor, parseErr := vervonomicon.MergeEnvironment(files, req.GetEnvironment())
		if parseErr != nil {
			return nil, rerrors.Wrap(parseErr, "error parsing stored vervonomicon")
		}

		if descriptor.Deployment.Env != nil {
			env := maps.Clone(*descriptor.Deployment.Env)
			applyDesiredEnvChanges(env, upgrade.GetExtraEnv(), upgrade.GetRemovedEnv())

			files, err = vervonomicon.WithEnv(files, req.GetEnvironment(), env)
			if err != nil {
				return nil, rerrors.Wrap(err, "error updating desired env")
			}

			isChanged = true
		}
	}

	if upgrade.GetPortsOverride() != nil {
		ports, convertErr := publishedPortsFromApi(upgrade.GetPortsOverride().GetPorts())
		if convertErr != nil {
			return nil, rerrors.Wrap(convertErr)
		}

		files, err = vervonomicon.WithPublished(files, req.GetEnvironment(), ports)
		if err != nil {
			return nil, rerrors.Wrap(err, "error updating published ports")
		}

		isChanged = true
	}

	if isChanged {
		err = provider.Vervonomicons().Put(ctx, serviceName, files)
		if err != nil {
			return nil, rerrors.Wrap(err, "error storing desired image")
		}
	}

	return &SyncVervonomiconPayload{ServiceName: serviceName, Upgrade: upgrade, IsForced: isForced}, nil
}

func applyDesiredEnvChanges(env map[string]verv.EnvEntry, extra map[string]string, removed []string) {
	for key, value := range extra {
		if current, ok := env[key]; ok && current.VervVariable != nil {
			continue
		}

		plain := value

		env[key] = verv.EnvEntry{Value: &plain}
	}

	for _, key := range removed {
		delete(env, key)
	}
}

func imageSyncNeeded(desired, live string, isForced bool) bool {
	return isForced || desired != live
}

func isPrimaryAppContainer(
	ctx context.Context, runtime container_runtime.ContainerRuntime, serviceName, containerId string,
) (bool, error) {
	req := &velez_api.ListSmerds_Request{}

	containers, err := runtime.ListContainers(ctx, req)
	if err != nil {
		return false, rerrors.Wrap(err, "error listing service containers")
	}

	primary, err := vervonomicon.SelectPrimaryServiceContainer(serviceName, containers, false)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	return primary != nil && primary.ID == containerId, nil
}
