package jobs

import (
	"context"
	"strings"

	"github.com/docker/docker/api/types/mount"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/patterns"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	DropRedisInstanceAction = "drop_redis_instance"
	maxServicesListLimit    = 1_000_000
)

type dropRedisTarget struct {
	serviceName string
	bareName    string
	envName     string
	volumes     []string
}

type dropRedisInstanceHandler struct {
	storage        storage.Storage
	secrets        secrets.Store
	services       service.VervServicesService
	configResolver service.ServiceConfigResolver
	runtimes       container_runtime.RuntimeResolver
	addressBook    service.AddressBook
}

func NewDropRedisInstanceHandler(
	store storage.Storage,
	secretsStore secrets.Store,
	services service.VervServicesService,
	configResolver service.ServiceConfigResolver,
	runtimes container_runtime.RuntimeResolver,
	addressBook service.AddressBook,
) TaskHandler {
	return &dropRedisInstanceHandler{
		storage:        store,
		secrets:        secretsStore,
		services:       services,
		configResolver: configResolver,
		runtimes:       runtimes,
		addressBook:    addressBook,
	}
}

func (h *dropRedisInstanceHandler) Action() string { return DropRedisInstanceAction }
func (h *dropRedisInstanceHandler) NewContext() TaskContext {
	return &velez_api.DropRedisInstanceTaskPayload{}
}

func (h *dropRedisInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.DropRedisInstanceTaskPayload)
	if !ok {
		panic("drop_redis_instance: mismatched task context")
	}

	serviceName, err := domain.RedisServiceName(p.GetName())
	if err != nil {
		serviceName = p.GetName()
	}

	bareName := strings.TrimPrefix(serviceName, labels.RedisNamePrefix)
	envName := p.GetEnvironment()

	if envName == "" {
		envName = environments.DefaultEnvironmentName
	}

	target := &dropRedisTarget{serviceName: serviceName, bareName: bareName, envName: envName}

	return []NamedJob{
		{Name: "collect_redis_volumes", Job: &collectRedisVolumesJob{handler: h, target: target}},
		{Name: "remove_redis_service", Job: &removeRedisServiceJob{handler: h, target: target}},
		{Name: "cleanup_redis_volumes", Job: &cleanupRedisVolumesJob{handler: h, target: target}},
		{Name: "delete_redis_secrets", Job: &deleteRedisSecretsJob{store: h.secrets, target: target}},
		{Name: "cleanup_redis_config", Job: &cleanupRedisConfigJob{handler: h, target: target}},
	}
}

type collectRedisVolumesJob struct {
	handler *dropRedisInstanceHandler
	target  *dropRedisTarget
}

func (j *collectRedisVolumesJob) Do(ctx context.Context) error {
	rt, err := j.handler.runtimes.Runtime(ctx, j.target.envName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	seen := make(map[string]struct{})
	volumes := make([]string, 0)

	for _, name := range []string{
		j.target.serviceName + domain.RedisVolumeSuffix,
		j.target.serviceName + "_data",
		j.target.serviceName + "-" + patterns.TailscaleSidecarSuffix,
	} {
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			volumes = append(volumes, name)
		}
	}

	listReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: j.target.serviceName}}

	summaries, err := rt.ListContainers(ctx, listReq)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, summary := range summaries {
		if summary.Labels[labels.VervServiceLabel] != j.target.serviceName {
			continue
		}

		info, found, inspectErr := rt.InspectAny(ctx, summary.ID)
		if inspectErr != nil || !found {
			continue
		}

		for _, m := range info.Mounts {
			if m.Type != mount.TypeVolume || m.Name == "" {
				continue
			}

			if _, ok := seen[m.Name]; !ok {
				seen[m.Name] = struct{}{}
				volumes = append(volumes, m.Name)
			}
		}
	}

	j.target.volumes = volumes

	return nil
}

type removeRedisServiceJob struct {
	handler *dropRedisInstanceHandler
	target  *dropRedisTarget
}

func (j *removeRedisServiceJob) Do(ctx context.Context) error {
	req := domain.RemoveServiceReq{
		Name:                 j.target.serviceName,
		DropRunningInstances: true,
		Environment:          j.target.envName,
	}

	err := j.handler.services.Remove(ctx, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type cleanupRedisVolumesJob struct {
	handler *dropRedisInstanceHandler
	target  *dropRedisTarget
}

func (j *cleanupRedisVolumesJob) Do(ctx context.Context) error {
	rt, err := j.handler.runtimes.Runtime(ctx, j.target.envName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("error resolving runtime for redis volume cleanup")

		return nil
	}

	for _, volume := range j.target.volumes {
		removeErr := rt.RemoveVolume(ctx, volume)
		if removeErr != nil {
			log.Ctx(ctx).Warn().Err(removeErr).Str("volume", volume).Msg("best-effort redis volume removal failed")
		}
	}

	return nil
}

type deleteRedisSecretsJob struct {
	store  secrets.Store
	target *dropRedisTarget
}

func (j *deleteRedisSecretsJob) Do(ctx context.Context) error {
	baseRefs := []domain.SecretRef{
		domain.RedisAdminPasswordSecretRef(j.target.bareName),
		domain.RedisPendingPasswordSecretRef(j.target.bareName),
	}

	extraRefs, listErr := j.store.ListRefs(ctx, domain.SecretScopeRedis, j.target.bareName)
	if listErr != nil {
		return rerrors.Wrap(listErr, "error listing redis secret refs for deletion")
	}

	refs := make([]domain.SecretRef, 0, len(baseRefs)+len(extraRefs))

	refs = append(refs, baseRefs...)
	refs = append(refs, extraRefs...)

	seen := make(map[string]struct{}, len(refs))
	for _, ref := range refs {
		key := ref.String()
		if _, ok := seen[key]; ok {
			continue
		}

		seen[key] = struct{}{}

		err := j.store.Delete(ctx, ref)
		if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
			return rerrors.Wrap(err, "error deleting redis secret")
		}
	}

	return nil
}

type cleanupRedisConfigJob struct {
	handler *dropRedisInstanceHandler
	target  *dropRedisTarget
}

func (j *cleanupRedisConfigJob) Do(ctx context.Context) error {
	err := j.handler.configResolver.Delete(ctx, j.target.serviceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	deps := j.handler.storage.ServiceDependencies()

	err = deps.DeleteDependenciesOf(ctx, j.target.serviceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	callers, err := deps.GetCallers(ctx, j.target.serviceName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, caller := range callers {
		if caller.SourceService == j.target.serviceName {
			continue
		}

		delErr := deps.DeleteDependency(ctx, caller.SourceService, j.target.serviceName)
		if delErr != nil {
			return rerrors.Wrap(delErr)
		}
	}

	j.unbindResources(ctx)
	j.dropAddresses(ctx)

	return nil
}

func (j *cleanupRedisConfigJob) unbindResources(ctx context.Context) {
	svcList, err := j.handler.storage.Services().List(ctx, domain.ListServicesReq{
		IncludeInternal: true,
		Paging:          domain.Paging{Limit: maxServicesListLimit},
	})
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("error listing services to unbind redis resource")

		return
	}

	for _, base := range svcList.Services {
		resources, resErr := j.handler.storage.ServiceResources().GetResources(ctx, base.Name)
		if resErr != nil {
			continue
		}

		for _, res := range resources {
			if res.LinkedServiceName != j.target.serviceName {
				continue
			}

			delErr := j.handler.storage.ServiceResources().DeleteResource(ctx, base.Name, res.Name)
			if delErr != nil {
				log.Ctx(ctx).Warn().Err(delErr).Msg("best-effort redis resource unbind failed")
			}
		}
	}
}

func (j *cleanupRedisConfigJob) dropAddresses(ctx context.Context) {
	if j.handler.addressBook == nil {
		return
	}

	err := j.handler.addressBook.Drop(ctx, j.target.serviceName)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Str("service", j.target.serviceName).Msg("best-effort redis address drop failed")
	}
}
