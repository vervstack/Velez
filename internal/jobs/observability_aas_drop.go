package jobs

import (
	"context"
	"strings"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	maxObsServicesListLimit = 1_000_000
	obsVolumeLegacySuffix   = "_data"
	obsStepRemoveSidecars   = "remove_obs_sidecars"
)

type obsDropPayloadView interface {
	GetName() string
	GetEnvironment() string
}

type dropObsTarget struct {
	serviceName string
	bareName    string
	envName     string
	spec        obsBackendSpec
}

type dropObsHandler struct {
	action string
	spec   obsBackendSpec
	deps   ObservabilityAASJobsDeps
	newCtx func() TaskContext
}

type removeObsSidecarsJob struct {
	target dropObsTarget
	deps   ObservabilityAASJobsDeps
}

type removeObsServiceJob struct {
	target dropObsTarget
	deps   ObservabilityAASJobsDeps
}

type cleanupObsVolumesJob struct {
	target dropObsTarget
	deps   ObservabilityAASJobsDeps
}

type deleteObsSecretsJob struct {
	target dropObsTarget
	deps   ObservabilityAASJobsDeps
}

type cleanupObsConfigJob struct {
	target dropObsTarget
	deps   ObservabilityAASJobsDeps
}

func newDropObsHandler(
	action string, spec obsBackendSpec, deps ObservabilityAASJobsDeps, newCtx func() TaskContext,
) TaskHandler {
	return &dropObsHandler{action: action, spec: spec, deps: deps, newCtx: newCtx}
}

func (h *dropObsHandler) Action() string { return h.action }

func (h *dropObsHandler) NewContext() TaskContext { return h.newCtx() }

func (h *dropObsHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(obsDropPayloadView)
	if !ok {
		panic("observability drop: mismatched task context")
	}

	serviceName := p.GetName()

	resolved, err := h.spec.serviceNameOf(serviceName)
	if err == nil {
		serviceName = resolved
	}

	bareName := strings.TrimPrefix(serviceName, h.spec.prefix)
	envName := p.GetEnvironment()

	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	target := dropObsTarget{
		serviceName: serviceName,
		bareName:    bareName,
		envName:     envName,
		spec:        h.spec,
	}

	return []NamedJob{
		{Name: "remove_obs_sidecars", Job: &removeObsSidecarsJob{target: target, deps: h.deps}},
		{Name: "remove_obs_service", Job: &removeObsServiceJob{target: target, deps: h.deps}},
		{Name: "cleanup_obs_volumes", Job: &cleanupObsVolumesJob{target: target, deps: h.deps}},
		{Name: "delete_obs_secrets", Job: &deleteObsSecretsJob{target: target, deps: h.deps}},
		{Name: "cleanup_obs_config", Job: &cleanupObsConfigJob{target: target, deps: h.deps}},
	}
}

func (j *removeObsSidecarsJob) Do(ctx context.Context) error {
	if j.deps.RuntimeResolver == nil {
		return nil
	}

	rt, err := j.deps.RuntimeResolver.Runtime(ctx, j.target.envName)
	if err != nil {
		return rerrors.Wrap(err, "error resolving runtime for sidecar cleanup")
	}

	listReq := &velez_api.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: j.target.serviceName},
	}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return rerrors.Wrap(err, "error listing service containers for sidecar cleanup")
	}

	for _, summary := range summaries {
		if summary.Labels[labels.VervServiceLabel] != j.target.serviceName ||
			summary.Labels[labels.Sidecar] != obsLabelTrue {
			continue
		}

		removeErr := rt.Remove(ctx, summary.ID)
		if removeErr != nil {
			log.Ctx(ctx).Warn().Err(removeErr).Str("service", j.target.serviceName).
				Msg("best-effort sidecar container removal failed")
		}
	}

	return nil
}

func (j *removeObsServiceJob) Do(ctx context.Context) error {
	if j.deps.VervServices == nil {
		return rerrors.Wrap(user_errors.ErrObservabilityTaskPayloadInvalid)
	}

	req := domain.RemoveServiceReq{
		Name:                 j.target.serviceName,
		DropRunningInstances: true,
		Environment:          j.target.envName,
	}

	err := j.deps.VervServices.Remove(ctx, req)
	if err != nil {
		return rerrors.Wrap(err, "error removing observability service")
	}

	return nil
}

func (j *cleanupObsVolumesJob) Do(ctx context.Context) error {
	if j.deps.RuntimeResolver == nil {
		return nil
	}

	rt, err := j.deps.RuntimeResolver.Runtime(ctx, j.target.envName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("error resolving runtime for observability volume cleanup")

		return nil
	}

	candidates := []string{
		j.target.serviceName + obsDataVolumeSuffix,
		j.target.serviceName + obsVolumeLegacySuffix,
		j.target.serviceName + obsDashVolumeSuffix,
	}

	for _, volume := range candidates {
		removeErr := rt.RemoveVolume(ctx, volume)
		if removeErr != nil {
			log.Ctx(ctx).Warn().Err(removeErr).Str("volume", volume).
				Msg("best-effort observability volume removal failed")
		}
	}

	return nil
}

func (j *deleteObsSecretsJob) Do(ctx context.Context) error {
	if j.deps.Secrets == nil {
		return nil
	}

	refs := make([]domain.SecretRef, 0, 1)
	if j.target.spec.engine == domain.ObservabilityEngineGrafana {
		refs = append(refs, domain.GrafanaAdminPasswordSecretRef(j.target.bareName))
	}

	extraRefs, err := j.deps.Secrets.ListRefs(ctx, j.target.spec.secretScope, j.target.bareName)
	if err != nil {
		return rerrors.Wrap(err, "error listing observability secret refs for deletion")
	}

	refs = append(refs, extraRefs...)

	seen := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		if ref.Scope != j.target.spec.secretScope || ref.Owner != j.target.bareName || ref.Key == "" {
			continue
		}

		key := ref.String()
		if _, ok := seen[key]; ok {
			continue
		}

		seen[key] = struct{}{}

		delErr := j.deps.Secrets.Delete(ctx, ref)
		if delErr != nil && !rerrors.Is(delErr, user_errors.ErrSecretNotFound) {
			return rerrors.Wrap(delErr, "error deleting observability secret")
		}
	}

	return nil
}

func (j *cleanupObsConfigJob) Do(ctx context.Context) error {
	if j.deps.ConfigResolver != nil {
		err := j.deps.ConfigResolver.Delete(ctx, j.target.serviceName)
		if err != nil {
			return rerrors.Wrap(err, "error deleting observability service config")
		}
	}

	if j.deps.Storage != nil {
		j.cleanupDependencies(ctx)
		j.unbindResources(ctx)
	}

	if j.deps.AddressBook != nil {
		err := j.deps.AddressBook.Drop(ctx, j.target.serviceName)
		if err != nil {
			log.Ctx(ctx).Warn().Err(err).Str("service", j.target.serviceName).
				Msg("best-effort observability address drop failed")
		}
	}

	return nil
}

func (j *cleanupObsConfigJob) cleanupDependencies(ctx context.Context) {
	deps := j.deps.Storage.ServiceDependencies()
	if deps == nil {
		return
	}

	err := deps.DeleteDependenciesOf(ctx, j.target.serviceName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("best-effort DeleteDependenciesOf failed")

		return
	}

	callers, err := deps.GetCallers(ctx, j.target.serviceName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("best-effort GetCallers failed")

		return
	}

	for _, caller := range callers {
		if caller.SourceService == j.target.serviceName {
			continue
		}

		delErr := deps.DeleteDependency(ctx, caller.SourceService, j.target.serviceName)
		if delErr != nil {
			log.Ctx(ctx).Warn().Err(delErr).Msg("best-effort DeleteDependency failed")
		}
	}
}

func (j *cleanupObsConfigJob) unbindResources(ctx context.Context) {
	svcList, err := j.deps.Storage.Services().List(ctx, domain.ListServicesReq{
		IncludeInternal: true,
		Paging:          domain.Paging{Limit: maxObsServicesListLimit},
	})
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("error listing services to unbind observability resource")

		return
	}

	for _, base := range svcList.Services {
		j.unbindServiceResource(ctx, base.Name)
	}
}

func (j *cleanupObsConfigJob) unbindServiceResource(ctx context.Context, ownerName string) {
	resources, err := j.deps.Storage.ServiceResources().GetResources(ctx, ownerName)
	if err != nil {
		return
	}

	for _, res := range resources {
		if res.LinkedServiceName != j.target.serviceName {
			continue
		}

		delErr := j.deps.Storage.ServiceResources().DeleteResource(ctx, ownerName, res.Name)
		if delErr != nil {
			log.Ctx(ctx).Warn().Err(delErr).Msg("best-effort observability resource unbind failed")
		}
	}
}
