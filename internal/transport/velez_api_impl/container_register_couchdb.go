package velez_api_impl

import (
	"context"

	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (impl *Impl) registerCouchdb(
	ctx context.Context, req *velez_api.RegisterContainer_Request,
) (*velez_api.RegisterContainer_Response, error) {
	name := req.GetCouchdb().GetInstanceName()
	if name == "" {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	err := domain.ValidateInstanceName(name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if req.GetRootContainerId() != "" || req.GetServiceContainerId() != "" || req.ImageTag != nil ||
		len(req.GetPorts()) != 0 || len(req.GetBindMountLinks()) != 0 {
		return nil, rerrors.Wrap(user_errors.ErrCouchdbPreservation)
	}

	_, err = impl.resolveEnvironment(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	serviceName := labels.CouchdbNamePrefix + name
	entityId := serviceName + "/" + uuid.NewString()
	payload := &velez_api.RegisterContainerTaskPayload{
		ContainerId:              req.GetContainerId(),
		Environment:              req.GetEnvironment(),
		ServiceName:              serviceName,
		Pattern:                  velez_api.ServicePattern_SERVICE_PATTERN_COUCHDB,
		CouchdbAdminUsername:     req.GetCouchdb().GetAdminUsername(),
		KeepPortMapping:          true,
		IsOnboardOptionsRecorded: true,
		IsOnboardCluster:         impl.vervServices.IsStatefull(),
		IsOnboardKeepingPorts:    true,
	}

	password := req.GetCouchdb().GetAdminPassword()
	if password != "" {
		ref := domain.CouchdbPendingPasswordSecretRef(name)

		err = impl.secrets.Put(ctx, ref, password)
		if err != nil {
			return nil, rerrors.Wrap(err, "error storing pending CouchDB admin password")
		}
	}

	_, err = impl.jobsEngine.Enqueue(ctx, entityId, jobs.RegisterContainerAction, payload)
	if err != nil {
		var cleanupErr error

		if password != "" {
			cleanupErr = impl.secrets.Delete(ctx, domain.CouchdbPendingPasswordSecretRef(name))
		}

		return nil, rerrors.Wrap(rerrors.Join(err, cleanupErr), "error enqueuing CouchDB onboarding")
	}

	resp := &velez_api.RegisterContainer_Response{EntityId: entityId, Action: jobs.RegisterContainerAction}

	return resp, nil
}
