package jobs

import (
	"context"
	"strconv"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/network_owner"
	"go.vervstack.ru/Velez/internal/domain/labels"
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
)

type VervonomiconProvider interface {
	Vervonomicons() storage.VervonomiconStorage
}

type SyncVervonomiconPayload struct {
	ServiceName string                             `json:"service_name"`
	Upgrade     *velez_api.UpgradeSmerdTaskPayload `json:"upgrade"`
	IsForced    bool                               `json:"is_forced,omitempty"`
	IsNoop      bool                               `json:"is_noop,omitempty"`
}

type syncVervonomiconHandler struct {
	storage  VervonomiconProvider
	runtimes container_runtime.RuntimeResolver
	upgrade  *upgradeSmerdHandler
}

func NewSyncVervonomiconHandler(
	storage VervonomiconProvider, runtimes container_runtime.RuntimeResolver, upgrade TaskHandler,
) TaskHandler {
	original, ok := upgrade.(*upgradeSmerdHandler)
	if !ok {
		panic("sync_vervonomicon: invalid upgrade handler")
	}

	base := *original

	base.preserveMemberNetwork = true

	return &syncVervonomiconHandler{storage: storage, runtimes: runtimes, upgrade: &base}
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

	diff := &diffVervonomiconJob{storage: h.storage, runtimes: h.runtimes, payload: p}
	upgradeJobs := h.upgrade.BuildJobs(p.Upgrade)

	extraJobs := 2

	jobs := make([]NamedJob, 0, len(upgradeJobs)+extraJobs)

	jobs = append(jobs, NamedJob{Name: "diff_vervonomicon", Job: diff})

	for _, upgradeJob := range upgradeJobs {
		jobs = append(jobs, NamedJob{Name: upgradeJob.Name, Job: &syncUpgradeJob{payload: p, inner: upgradeJob.Job}})
	}

	networks := &syncNetworksJob{storage: h.storage, runtimes: h.runtimes, payload: p}

	jobs = append(jobs, NamedJob{Name: "sync_networks", Job: networks})

	return jobs
}

type diffVervonomiconJob struct {
	storage  VervonomiconProvider
	runtimes container_runtime.RuntimeResolver
	payload  *SyncVervonomiconPayload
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

	isPrimary, err := isPrimaryAppContainer(ctx, runtime, p.ServiceName, info.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !isPrimary {
		return rerrors.Wrap(errSyncNotPrimary)
	}

	req.Image = image
	p.IsNoop = !imageSyncNeeded(image, info.Config.Image, p.IsForced)

	if p.IsNoop {
		return nil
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

type syncUpgradeJob struct {
	payload *SyncVervonomiconPayload
	inner   Job
}

func (j *syncUpgradeJob) Do(ctx context.Context) error {
	if j.payload.IsNoop {
		return nil
	}

	err := j.inner.Do(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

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

	if isImageChanged && req.GetImage() != "" {
		files, err = vervonomicon.WithImage(files, req.GetEnvironment(), req.GetImage())
		if err != nil {
			return nil, rerrors.Wrap(err, "error updating desired image")
		}

		err = provider.Vervonomicons().Put(ctx, serviceName, files)
		if err != nil {
			return nil, rerrors.Wrap(err, "error storing desired image")
		}
	}

	return &SyncVervonomiconPayload{ServiceName: serviceName, Upgrade: upgrade, IsForced: isForced}, nil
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
