package velez_api_impl

import (
	"context"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func couchdbBareName(serviceName string) string {
	return strings.TrimPrefix(serviceName, labels.CouchdbNamePrefix)
}

func validateCouchdbPattern(couchdb *velez_api.RegisterContainer_Request_CouchdbPattern) error {
	name := couchdb.GetInstanceName()
	if name == "" {
		return rerrors.Wrap(user_errors.ErrCouchdbRequestRequired)
	}

	err := domain.ValidateInstanceName(name)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func applyCouchdbPattern(payload *velez_api.RegisterContainerTaskPayload, req *velez_api.RegisterContainer_Request) {
	couchdb := req.GetCouchdb()
	if couchdb == nil {
		return
	}

	payload.Pattern = velez_api.ServicePattern_SERVICE_PATTERN_COUCHDB
	payload.CouchdbAdminUsername = couchdb.GetAdminUsername()
}

func (impl *Impl) putPendingCouchdbPassword(ctx context.Context, req *velez_api.RegisterContainer_Request) error {
	password := req.GetCouchdb().GetAdminPassword()
	if password == "" {
		return nil
	}

	err := impl.secrets.Put(ctx, domain.CouchdbPendingPasswordSecretRef(couchdbBareName(req.GetServiceName())), password)
	if err != nil {
		return rerrors.Wrap(err, "error storing pending CouchDB admin password")
	}

	return nil
}

func (impl *Impl) dropPendingCouchdbPassword(ctx context.Context, bareName string) {
	_ = impl.secrets.Delete(ctx, domain.CouchdbPendingPasswordSecretRef(bareName))
}
