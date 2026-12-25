package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	"go.redsock.ru/rerrors"
	protobuf "google.golang.org/protobuf/proto"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
)

const (
	onboardPreviewSecretScope = "onboard-preview-pending"
	onboardPreviewSecretKey   = "snapshot"
)

func RegisteredOnboardPreviewSecretRef(owner string) domain.SecretRef {
	return domain.SecretRef{Scope: onboardPreviewSecretScope, Owner: owner, Key: onboardPreviewSecretKey}
}

type checkOnboardPreviewJob struct {
	payload  *pb.RegisterContainerTaskPayload
	runtimes container_runtime.RuntimeResolver
	storage  storage.Storage
	secrets  secrets.Store
}

func (j *checkOnboardPreviewJob) Do(ctx context.Context) error {
	if j.payload.GetOnboardPreviewSecretOwner() == "" {
		if !j.payload.GetIsOnboardOptionsRecorded() {
			return rerrors.Wrap(user_errors.ErrOnboardOptionsMissing)
		}

		return nil
	}

	snapshot, err := j.load(ctx)
	if err != nil {
		return rerrors.Wrap(err)
	}

	files, err := j.storage.Vervonomicons().Get(ctx, j.payload.GetServiceName())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !reflect.DeepEqual(files, snapshot.Base) {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	runtime, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err)
	}

	service, found, err := runtime.InspectAny(ctx, j.payload.GetContainerId())
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	networkId := j.payload.GetPreviousRootContainerId()
	if networkId == "" {
		networkId = j.payload.GetRootContainerId()
	}

	if networkId == "" {
		networkId = j.payload.GetContainerId()
	}

	network, found, err := runtime.InspectAny(ctx, networkId)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !found {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	register := &pb.RegisterContainer_Request{}

	err = protobuf.Unmarshal(snapshot.Request, register)
	if err != nil {
		return rerrors.Wrap(err)
	}

	opts := vervonomicon.OnboardOptions{
		ServiceName: j.payload.GetServiceName(), Environment: j.payload.GetEnvironment(), ImageTag: j.payload.GetImageTag(),
		ImageName:      j.payload.GetTargetImage(),
		IsKeepingPorts: j.payload.GetKeepPortMapping(), IsCluster: j.payload.GetIsOnboardCluster(),
		Ports: j.payload.GetPorts(), BindMountLinks: j.payload.GetBindMountLinks(),
	}
	if (register.GetRootContainerId() != "" || register.GetServiceContainerId() != "") && !register.GetReplaceRootPorts() {
		opts.IsKeepingPorts = true
	}

	target, err := vervonomicon.OnboardFiles(files, service, network, opts)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !reflect.DeepEqual(target, snapshot.Target) {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	descriptor, err := vervonomicon.MergeEnvironment(target, opts.Environment)
	if err != nil {
		return rerrors.Wrap(err)
	}

	blocks := vervonomicon.OnboardDiffBlocks(service, network, opts, descriptor)

	actual, err := json.Marshal(blocks)
	if err != nil {
		return rerrors.Wrap(err)
	}

	expected, err := json.Marshal(snapshot.Blocks)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !bytes.Equal(actual, expected) {
		return rerrors.Wrap(user_errors.ErrOnboardPreviewStale)
	}

	return nil
}

func (j *checkOnboardPreviewJob) Rollback(ctx context.Context) error {
	return deleteOnboardPreview(ctx, j.secrets, j.payload.GetOnboardPreviewSecretOwner())
}

func (j *checkOnboardPreviewJob) load(ctx context.Context) (vervonomicon.OnboardSnapshot, error) {
	var snapshot vervonomicon.OnboardSnapshot

	value, err := j.secrets.Get(ctx, RegisteredOnboardPreviewSecretRef(j.payload.GetOnboardPreviewSecretOwner()))
	if err != nil {
		return snapshot, rerrors.Wrap(err)
	}

	err = json.Unmarshal([]byte(value), &snapshot)
	if err != nil {
		return snapshot, rerrors.Wrap(err)
	}

	return snapshot, nil
}

type deleteOnboardPreviewJob struct {
	payload *pb.RegisterContainerTaskPayload
	secrets secrets.Store
}

func (j *deleteOnboardPreviewJob) Do(ctx context.Context) error {
	return deleteOnboardPreview(ctx, j.secrets, j.payload.GetOnboardPreviewSecretOwner())
}

func deleteOnboardPreview(ctx context.Context, store secrets.Store, owner string) error {
	if owner == "" {
		return nil
	}

	err := store.Delete(ctx, RegisteredOnboardPreviewSecretRef(owner))
	if err != nil && !rerrors.Is(err, user_errors.ErrSecretNotFound) {
		return rerrors.Wrap(err)
	}

	return nil
}
