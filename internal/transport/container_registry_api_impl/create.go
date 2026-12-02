package container_registry_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

// CreateRegistryInstance enqueues the create_registry_instance task and
// returns immediately with the entity_id/action pair TasksApi.WatchTask
// needs to stream its progress - mirrors control_plane_api_impl.EnablePlugin.
// Callers refetch ListRegistryInstances once the watched task reaches DONE;
// the response never carries the built instance.
func (impl *Impl) CreateRegistryInstance(
	ctx context.Context,
	req *pb.CreateRegistryInstance_Request,
) (*pb.CreateRegistryInstance_Response, error) {
	err := user_errors.ValidatePublishedPort(req.IsPortPublished, req.ExposeToPort)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	serviceReq := domain.CreateRegistryInstanceReq{
		Name:            req.GetName(),
		Environment:     req.GetEnvironment(),
		Box:             req.GetBox(),
		ExposeToPort:    req.GetExposeToPort(),
		IsPortPublished: req.IsPortPublished,
		OwnerService:    req.GetOwnerService(),
		EnableUi:        req.GetEnableUi(),
		S3Storage:       registryS3StorageFromPb(req.GetS3Storage()),
	}

	err = impl.containerRegistryService.CreateRegistryInstance(ctx, serviceReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error creating registry instance")
	}

	resp := &pb.CreateRegistryInstance_Response{
		EntityId: req.GetName(),
		Action:   jobs.CreateRegistryInstanceAction,
	}

	return resp, nil
}

func registryS3StorageFromPb(s3Storage *pb.RegistryS3Storage) *domain.RegistryS3Storage {
	if s3Storage == nil {
		return nil
	}

	return &domain.RegistryS3Storage{
		InstanceName: s3Storage.GetInstanceName(),
		BucketName:   s3Storage.GetBucketName(),
	}
}
