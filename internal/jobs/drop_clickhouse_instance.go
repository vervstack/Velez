package jobs

import (
	"context"
	"strings"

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
)

type dropClickhouseInstanceHandler struct {
	storage     storage.Storage
	services    service.VervServicesService
	secrets     secrets.Store
	config      service.ServiceConfigResolver
	runtimes    container_runtime.RuntimeResolver
	addressBook service.AddressBook
}

func NewDropClickhouseInstanceHandler(
	storage storage.Storage, secretsStore secrets.Store, services service.VervServicesService,
	config service.ServiceConfigResolver, runtimes container_runtime.RuntimeResolver, addressBook service.AddressBook,
) TaskHandler {
	return &dropClickhouseInstanceHandler{
		storage: storage, secrets: secretsStore, services: services, config: config,
		runtimes: runtimes, addressBook: addressBook,
	}
}

func (h *dropClickhouseInstanceHandler) Action() string {
	return DropClickhouseInstanceAction
}

func (h *dropClickhouseInstanceHandler) NewContext() TaskContext {
	return &velez_api.DropClickhouseInstanceTaskPayload{}
}

func (h *dropClickhouseInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	payload, ok := taskCtx.(*velez_api.DropClickhouseInstanceTaskPayload)
	if !ok {
		panic("drop_clickhouse_instance: BuildJobs called with mismatched TaskContext type")
	}

	return []NamedJob{
		{Name: "remove_clickhouse_service", Job: &removeClickhouseServiceJob{services: h.services, name: payload.GetName()}},
		{Name: "cleanup_clickhouse_volumes", Job: &cleanupClickhouseVolumesJob{
			handler: h, name: payload.GetName(), environment: payload.GetEnvironment(),
		}},
		{Name: "delete_clickhouse_secrets", Job: &deleteClickhouseSecretsJob{store: h.secrets, name: payload.GetName()}},
		{Name: "cleanup_clickhouse_config", Job: &cleanupClickhouseConfigJob{handler: h, name: payload.GetName()}},
	}
}

type removeClickhouseServiceJob struct {
	services service.VervServicesService
	name     string
}

func (j *removeClickhouseServiceJob) Do(ctx context.Context) error {
	serviceName := normalizeClickhouseServiceName(j.name)
	req := domain.RemoveServiceReq{Name: serviceName, DropRunningInstances: true}

	err := j.services.Remove(ctx, req)
	if err != nil {
		return rerrors.Wrap(err, "remove clickhouse service")
	}

	return nil
}

type cleanupClickhouseVolumesJob struct {
	handler     *dropClickhouseInstanceHandler
	name        string
	environment string
}

func (j *cleanupClickhouseVolumesJob) Do(ctx context.Context) error {
	serviceName := normalizeClickhouseServiceName(j.name)

	rt, err := j.handler.runtimes.Runtime(ctx, clickhouseEnvironmentOrDefault(j.environment))
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("error resolving runtime for clickhouse volume cleanup")

		return nil
	}

	volumes := []string{
		domain.ClickhouseDataVolumeNameFor(serviceName),
		serviceName + "-" + patterns.TailscaleSidecarSuffix,
	}

	for _, volume := range volumes {
		removeErr := rt.RemoveVolume(ctx, volume)
		if removeErr != nil {
			log.Ctx(ctx).Warn().Err(removeErr).Str("volume", volume).Msg("error removing clickhouse volume")
		}
	}

	return nil
}

type deleteClickhouseSecretsJob struct {
	store secrets.Store
	name  string
}

func (j *deleteClickhouseSecretsJob) Do(ctx context.Context) error {
	serviceName := normalizeClickhouseServiceName(j.name)
	bare := strings.TrimPrefix(serviceName, labels.ClickhouseNamePrefix)

	err := j.store.Delete(ctx, domain.ClickhouseAdminPasswordSecretRef(bare))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err, "delete clickhouse admin password secret")
	}

	return nil
}

type cleanupClickhouseConfigJob struct {
	handler *dropClickhouseInstanceHandler
	name    string
}

func (j *cleanupClickhouseConfigJob) Do(ctx context.Context) error {
	serviceName := normalizeClickhouseServiceName(j.name)

	err := j.handler.config.Delete(ctx, serviceName)
	if err != nil {
		return rerrors.Wrap(err, "delete clickhouse rendered config")
	}

	err = j.handler.storage.ServiceDependencies().DeleteDependenciesOf(ctx, serviceName)
	if err != nil {
		return rerrors.Wrap(err, "delete clickhouse service dependencies")
	}

	err = j.handler.addressBook.Drop(ctx, serviceName)
	if err != nil {
		return rerrors.Wrap(err, "drop clickhouse address book entries")
	}

	return nil
}

func normalizeClickhouseServiceName(name string) string {
	if strings.HasPrefix(name, labels.ClickhouseNamePrefix) {
		return name
	}

	return labels.ClickhouseNamePrefix + name
}
