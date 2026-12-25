package jobs

import (
	"context"
	"reflect"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

type registerVervonomiconJob struct {
	payload  *velez_api.RegisterContainerTaskPayload
	runtimes container_runtime.RuntimeResolver
	storage  storage.Storage
	secrets  secrets.Store
}

func (j *registerVervonomiconJob) Do(ctx context.Context) error {
	if j.payload.GetOnboardPreviewSecretOwner() != "" {
		return j.storePreview(ctx)
	}

	if !j.payload.GetIsOnboardOptionsRecorded() {
		return rerrors.Wrap(user_errors.ErrOnboardOptionsMissing)
	}

	runtime, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	service, found, err := runtime.InspectAny(ctx, j.payload.GetContainerName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found {
		return rerrors.Wrap(user_errors.ErrRegisterContainerNotFound)
	}

	root := service
	rootName := j.payload.GetRootContainerName()

	if j.payload.GetPreviousRootContainerName() != "" {
		rootName = j.payload.GetPreviousRootContainerName()
	}

	if rootName != "" {
		root, found, err = runtime.InspectAny(ctx, rootName)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if !found {
			return rerrors.Wrap(user_errors.ErrRegisterContainerNotFound)
		}
	}

	files, err := j.storage.Vervonomicons().Get(ctx, j.payload.GetServiceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	opts := vervonomicon.OnboardOptions{
		ServiceName: j.payload.GetServiceName(), Environment: j.payload.GetEnvironment(),
		IsKeepingPorts: j.payload.GetIsOnboardKeepingPorts(), IsCluster: j.payload.GetIsOnboardCluster(),
		ImageTag: j.payload.GetImageTag(), BindMountLinks: j.payload.GetBindMountLinks(), Ports: j.payload.GetPorts(),
		ImageName: j.payload.GetTargetImage(),
	}

	files, err = vervonomicon.OnboardFiles(files, service, root, opts)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = j.storage.Vervonomicons().Put(ctx, j.payload.GetServiceName(), files)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (j *registerVervonomiconJob) Rollback(ctx context.Context) error {
	if j.payload.GetOnboardPreviewSecretOwner() == "" {
		return nil
	}

	check := checkOnboardPreviewJob{payload: j.payload, secrets: j.secrets}

	snapshot, err := check.load(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	restored, err := j.storage.Vervonomicons().CompareAndSet(
		ctx, j.payload.GetServiceName(), snapshot.Target, snapshot.Base,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !restored {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	return nil
}

func (j *registerVervonomiconJob) storePreview(ctx context.Context) error {
	check := checkOnboardPreviewJob{payload: j.payload, secrets: j.secrets}

	snapshot, err := check.load(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	stored, err := j.storage.Vervonomicons().CompareAndSet(
		ctx, j.payload.GetServiceName(), snapshot.Base, snapshot.Target,
	)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if stored {
		return nil
	}

	current, err := j.storage.Vervonomicons().Get(ctx, j.payload.GetServiceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !reflect.DeepEqual(current, snapshot.Target) {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	return nil
}
