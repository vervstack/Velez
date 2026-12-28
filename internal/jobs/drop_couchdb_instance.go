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
	"go.vervstack.ru/Velez/internal/storage/environments"
)

const (
	DropCouchdbInstanceAction = "drop_couchdb_instance"
)

type dropCouchdbInstanceHandler struct {
	storage     storage.Storage
	services    service.VervServicesService
	secrets     secrets.Store
	config      service.ServiceConfigResolver
	runtimes    container_runtime.RuntimeResolver
	addressBook service.AddressBook
}

func NewDropCouchdbInstanceHandler(
	storage storage.Storage, secrets secrets.Store, services service.VervServicesService,
	config service.ServiceConfigResolver, runtimes container_runtime.RuntimeResolver, addressBook service.AddressBook,
) TaskHandler {
	return &dropCouchdbInstanceHandler{
		storage: storage, secrets: secrets, services: services, config: config, runtimes: runtimes, addressBook: addressBook,
	}
}
func (h *dropCouchdbInstanceHandler) Action() string { return DropCouchdbInstanceAction }
func (h *dropCouchdbInstanceHandler) NewContext() TaskContext {
	return &velez_api.DropCouchdbInstanceTaskPayload{}
}
func (h *dropCouchdbInstanceHandler) BuildJobs(taskCtx TaskContext) []NamedJob {
	p, ok := taskCtx.(*velez_api.DropCouchdbInstanceTaskPayload)
	if !ok {
		panic("drop_couchdb_instance: mismatched task context")
	}

	return []NamedJob{
		{Name: "remove_couchdb_service", Job: &removeCouchdbJob{handler: h, name: p.GetName()}},
		{Name: "cleanup_couchdb_volumes", Job: &cleanupCouchdbVolumeJob{handler: h, name: p.GetName()}},
		{Name: "delete_couchdb_secrets", Job: &deleteCouchdbSecretJob{store: h.secrets, name: p.GetName()}},
		{Name: "cleanup_couchdb_config", Job: &cleanupCouchdbConfigJob{handler: h, name: p.GetName()}},
	}
}

type removeCouchdbJob struct {
	handler *dropCouchdbInstanceHandler
	name    string
}

func (j *removeCouchdbJob) Do(ctx context.Context) error {
	req := domain.RemoveServiceReq{Name: j.name, DropRunningInstances: true}

	err := j.handler.services.Remove(ctx, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type cleanupCouchdbVolumeJob struct {
	handler *dropCouchdbInstanceHandler
	name    string
}

func (j *cleanupCouchdbVolumeJob) Do(ctx context.Context) error {
	env, err := environments.Resolve(ctx, j.handler.storage.Environments(), environments.DefaultEnvironmentName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	runtime, err := j.handler.runtimes.Runtime(ctx, env.Name)
	if err != nil {
		log.Warn().Err(err).Msg("error resolving runtime for couchdb volume cleanup")

		return nil
	}

	for _, name := range []string{j.name + "_data", j.name + "-" + patterns.TailscaleSidecarSuffix} {
		removeErr := runtime.RemoveVolume(ctx, name)
		if removeErr != nil {
			log.Warn().Err(removeErr).Str("volume", name).Msg("error removing couchdb volume")
		}
	}

	return nil
}

type deleteCouchdbSecretJob struct {
	store secrets.Store
	name  string
}

func (j *deleteCouchdbSecretJob) Do(ctx context.Context) error {
	err := j.store.Delete(ctx, domain.CouchdbAdminPasswordSecretRef(strings.TrimPrefix(j.name, labels.CouchdbNamePrefix)))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err)
	}

	return nil
}

type cleanupCouchdbConfigJob struct {
	handler *dropCouchdbInstanceHandler
	name    string
}

func (j *cleanupCouchdbConfigJob) Do(ctx context.Context) error {
	err := j.handler.config.Delete(ctx, j.name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.handler.storage.ServiceDependencies().DeleteDependenciesOf(ctx, j.name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.handler.addressBook.Drop(ctx, j.name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
