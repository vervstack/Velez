package jobs

import (
	"context"
	"database/sql"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/services_queries"
)

type detachGarageJob struct {
	storage  storage.Storage
	runtimes container_runtime.RuntimeResolver
	payload  *velez_api.DropS3InstanceTaskPayload
}

func (j *detachGarageJob) Do(ctx context.Context) error {
	if j.payload.GetBoundServiceId() != 0 {
		return j.detachBinding(ctx)
	}

	runtime, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	info, found, err := runtime.InspectAny(ctx, j.payload.GetGarageContainerId())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found {
		return nil
	}

	if info.Config == nil {
		return rerrors.Wrap(user_errors.ErrS3InstanceNotFound)
	}

	originalId := info.Config.Labels[labels.OnboardedFromLabel]
	if originalId == "" || info.Config.Labels[labels.S3InstanceLabel] != j.payload.GetName() {
		return rerrors.Wrap(user_errors.ErrS3InstanceNotFound)
	}

	replacer, ok := runtime.(container_runtime.ReversibleContainerReplacer)
	if !ok {
		return rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	err = replacer.DetachAdoptedContainer(ctx, info, waitForReplacementGarage(ctx, runtime))
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *detachGarageJob) detachBinding(ctx context.Context) error {
	name := j.payload.GetName()
	params := services_queries.DeleteAdoptedServiceParams{
		ID:   j.payload.GetBoundServiceId(),
		Name: domain.S3ServiceName(name),
	}

	// Deleting the service also removes its binding and deployment via foreign keys.
	err := j.storage.TxManager().Execute(func(tx *sql.Tx) error {
		count, txErr := services_queries.New(tx).DeleteAdoptedService(ctx, params)
		if txErr != nil {
			return rerrors.Wrap(txErr)
		}

		if count == 0 {
			return nil
		}

		cleanup := deleteS3SecretsJob{name: name, secrets: secrets.NewForTransaction(tx)}

		return cleanup.Do(ctx)
	})
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
