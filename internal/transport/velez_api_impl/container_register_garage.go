package velez_api_impl

import (
	"context"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (impl *Impl) registerGarage(
	ctx context.Context, req *velez_api.RegisterContainer_Request,
) (*velez_api.RegisterContainer_Response, error) {
	name := req.GetS3().GetInstanceName()
	if name == "" {
		return nil, rerrors.Wrap(user_errors.ErrS3InstanceNameRequired)
	}

	err := domain.ValidateInstanceName(name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if req.GetRootContainerId() != "" || req.GetServiceContainerId() != "" || req.ImageTag != nil ||
		len(req.GetPorts()) != 0 || len(req.GetBindMountLinks()) != 0 {
		return nil, rerrors.Wrap(user_errors.ErrGaragePreservation)
	}

	_, err = impl.resolveEnvironment(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	serviceName := domain.S3ServiceName(name)
	entityId := serviceName + "/" + uuid.NewString()
	payload := &velez_api.RegisterContainerTaskPayload{
		ContainerId:    req.GetContainerId(),
		Environment:    req.GetEnvironment(),
		ServiceName:    serviceName,
		S3InstanceName: name,
	}

	token := req.GetS3().GetAdminToken()
	if token != "" {
		ref := jobs.RegisteredGaragePendingSecretRef(entityId)

		err = impl.secrets.Put(ctx, ref, token)
		if err != nil {
			return nil, rerrors.Wrap(err, "error storing pending Garage admin token")
		}

		payload.GaragePendingSecretOwner = entityId
	}

	_, err = impl.jobsEngine.Enqueue(ctx, entityId, jobs.RegisterContainerAction, payload)
	if err != nil {
		cleanupErr := jobs.DeletePendingGarageSecret(ctx, impl.secrets, payload.GetGaragePendingSecretOwner())

		return nil, rerrors.Wrap(rerrors.Join(err, cleanupErr), "error enqueuing Garage onboarding")
	}

	resp := &velez_api.RegisterContainer_Response{EntityId: entityId, Action: jobs.RegisterContainerAction}

	return resp, nil
}
