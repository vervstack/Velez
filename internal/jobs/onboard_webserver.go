package jobs

import (
	"context"
	"maps"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/domain/probes"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/service_manager/container_manager"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	OnboardWebServerAction = "onboard_webserver"
)

type onboardWebServerHandler struct {
	dataStorage storage.Storage
	runtimes    container_runtime.RuntimeResolver
	addressBook service.AddressBook
}

func NewOnboardWebServerHandler(
	dataStorage storage.Storage, runtimes container_runtime.RuntimeResolver, addressBook service.AddressBook,
) TaskHandler {
	return &onboardWebServerHandler{dataStorage: dataStorage, runtimes: runtimes, addressBook: addressBook}
}

func (h *onboardWebServerHandler) Action() string { return OnboardWebServerAction }

func (h *onboardWebServerHandler) NewContext() TaskContext {
	return &velez_api.OnboardWebServerTaskPayload{}
}

func (h *onboardWebServerHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.OnboardWebServerTaskPayload)
	if !ok {
		panic("onboard_webserver: mismatched TaskContext")
	}

	job := &adoptWebServerJob{dataStorage: h.dataStorage, runtimes: h.runtimes, payload: payload}

	return []NamedJob{
		{Name: "adopt_webserver", Job: job},
		{
			Name: stepSyncAddresses,
			Job:  &syncAddressesJob{addressBook: h.addressBook, root: staticRootService(payload.GetName())},
		},
	}
}

// ValidateWebServerSource checks the live container both when adoption is
// requested and immediately before applying it.
func ValidateWebServerSource(info container.InspectResponse) error {
	if !isRunningOnboardingSource(info.State) {
		return user_errors.New("the WebServer container must be running")
	}

	if info.Config == nil || info.HostConfig == nil {
		return user_errors.New("the WebServer container configuration is unavailable")
	}

	if info.Config.Labels[labels.VervServiceLabel] != "" ||
		info.Config.Labels[labels.CreatedWithVelezLabel] == vervConfigLabelEnabled {
		return rerrors.Wrap(user_errors.ErrContainerAlreadyLinked)
	}

	if !container_manager.IsWebServerImage(info.Config.Image) {
		return user_errors.New("the WebServer container must use an nginx or angie image")
	}

	if container_manager.HasWebServerConfigMount(info.Mounts) {
		return nil
	}

	return user_errors.New("the WebServer container needs a bind mount or volume at " + domain.WebServerConfigDir)
}

func isRunningOnboardingSource(state *container.State) bool {
	return state != nil && state.Running && !state.Paused && !state.Restarting
}

type adoptWebServerJob struct {
	dataStorage storage.Storage
	runtimes    container_runtime.RuntimeResolver
	payload     *velez_api.OnboardWebServerTaskPayload
}

func (j *adoptWebServerJob) Do(ctx context.Context) error {
	p := j.payload

	runtime, err := j.runtimes.Runtime(ctx, p.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	info, found, err := runtime.InspectAny(ctx, p.GetContainerName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if found && info.Config != nil && info.Config.Labels[labels.WebServerInstanceLabel] == p.GetName() &&
		info.Config.Labels[labels.WebServerOriginalIdLabel] == p.GetContainerId() {
		return nil
	}

	if !found || info.ID != p.GetContainerId() {
		return rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	err = ValidateWebServerSource(info)
	if err != nil {
		if rerrors.Is(err, user_errors.ErrContainerAlreadyLinked) {
			return rerrors.Wrap(err)
		}

		return rerrors.Wrap(user_errors.ErrOnboardingCandidateStale)
	}

	overlay := registeredServiceLabels(p.GetName())

	err = probes.Pack(overlay, p.GetLivenessProbe(), p.GetReadinessProbe())
	if err != nil {
		return rerrors.Wrap(err)
	}

	overlay[labels.WebServerInstanceLabel] = p.GetName()
	overlay[labels.ServiceTypeLabel] = "WebServer"

	if j.dataStorage.IsStatefull() {
		return j.bind(ctx, info, overlay)
	}

	_, err = j.dataStorage.Services().GetByName(ctx, p.GetName())
	if err == nil {
		return rerrors.Wrap(user_errors.ErrWebServerExists)
	}

	if !rerrors.Is(err, user_errors.ErrStorageNotFound) {
		return rerrors.Wrap(err)
	}

	overlay[labels.WebServerOriginalIdLabel] = info.ID

	merged := make(map[string]string, len(info.Config.Labels)+len(overlay))
	maps.Copy(merged, info.Config.Labels)
	maps.Copy(merged, overlay)

	return replaceWebServerLabels(ctx, runtime, info, merged, "")
}

func (j *adoptWebServerJob) bind(ctx context.Context, info container.InspectResponse, overlay map[string]string) error {
	p := j.payload

	bindings, err := boundServiceNames(ctx, j.dataStorage.Containers(), p.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if name := bindings[p.GetContainerName()]; name != "" {
		if name == p.GetName() {
			return nil
		}

		return rerrors.Wrap(user_errors.ErrContainerAlreadyLinked)
	}

	_, err = j.dataStorage.Services().GetByName(ctx, p.GetName())
	if err == nil {
		return rerrors.Wrap(user_errors.ErrWebServerExists)
	}

	if !rerrors.Is(err, user_errors.ErrStorageNotFound) {
		return rerrors.Wrap(err)
	}

	register := &velez_api.RegisterContainerTaskPayload{
		ContainerId: info.ID, ContainerName: p.GetContainerName(), ImageName: info.Config.Image,
		ServiceName: p.GetName(), Environment: p.GetEnvironment(), KeepPortMapping: true,
	}

	for _, point := range info.Mounts {
		if point.Type != mount.TypeBind {
			continue
		}

		link := &bindMountLink{Source: point.Source, IsKeptAsBind: true}

		register.BindMountLinks = append(register.BindMountLinks, link)
	}

	whitelist := &whitelistImageJob{
		dataStorage: j.dataStorage, runtimes: j.runtimes, req: register, root: register, container: register,
	}

	err = whitelist.Do(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	upsert := &upsertRegisteredServiceJob{dataStorage: j.dataStorage, req: register, ctx: register}

	err = upsert.Do(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	bind := &bindExistingContainerJob{
		dataStorage: j.dataStorage, runtimes: j.runtimes, req: register,
		container: register, service: register, extraLabels: overlay,
		livenessProbe: p.GetLivenessProbe(), readinessProbe: p.GetReadinessProbe(),
	}

	err = bind.Do(ctx)
	if err != nil {
		return rerrors.Join(err, j.dataStorage.Services().Delete(ctx, p.GetName()))
	}

	return nil
}

func replaceWebServerLabels(
	ctx context.Context, runtime container_runtime.ContainerRuntime,
	info container.InspectResponse, targetLabels map[string]string, originalId string,
) error {
	replacer, ok := runtime.(container_runtime.ContainerLabelReplacer)
	if !ok {
		return user_errors.New("this runtime does not support WebServer container replacement")
	}

	err := replacer.ReplaceContainerLabels(ctx, info, targetLabels, originalId)
	if err != nil {
		return rerrors.Wrap(err, "error replacing WebServer container")
	}

	return nil
}
