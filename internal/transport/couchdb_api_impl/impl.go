// Package couchdb_api_impl implements the CouchdbAPI gRPC/HTTP transport.
package couchdb_api_impl

import (
	"context"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"
	"google.golang.org/grpc"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/transport/common"
)

type Impl struct {
	velez_api.UnimplementedCouchdbAPIServer

	couchdb      service.CouchdbService
	provisioning service.ProvisioningService
}

func New(services service.Services) *Impl {
	return &Impl{
		couchdb:      services.Couchdb(),
		provisioning: services.Provisioning(),
	}
}

func (i *Impl) Register(server grpc.ServiceRegistrar) {
	velez_api.RegisterCouchdbAPIServer(server, i)
}
func (i *Impl) Gateway(ctx context.Context, endpoint string, opts ...grpc.DialOption) (string, http.Handler) {
	mux := runtime.NewServeMux()

	err := velez_api.RegisterCouchdbAPIHandlerFromEndpoint(ctx, mux, endpoint, opts)
	if err != nil {
		log.Error().Err(err).Msg("error registering grpc2http handler")
	}

	return "/api/couchdb/", mux
}

func (i *Impl) CreateCouchdbInstance(
	ctx context.Context, req *velez_api.CreateCouchdbInstance_Request,
) (*velez_api.CreateCouchdbInstance_Response, error) {
	resp, err := i.couchdb.CreateInstance(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListCouchdbInstances(
	ctx context.Context, _ *velez_api.ListCouchdbInstances_Request,
) (*velez_api.ListCouchdbInstances_Response, error) {
	resp, err := i.couchdb.ListInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing couchdb instances")
	}

	tasks, err := i.provisioning.List(ctx, jobs.CreateCouchdbInstanceAction, jobs.DropCouchdbInstanceAction)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing provisioning tasks")
	}

	resp.Provisioning = common.ProvisioningTasksToPb(tasks)

	return resp, nil
}

func (i *Impl) DropCouchdbInstance(
	ctx context.Context, req *velez_api.DropCouchdbInstance_Request,
) (*velez_api.DropCouchdbInstance_Response, error) {
	resp, err := i.couchdb.DropInstance(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetCouchdbInstanceCredentials(
	ctx context.Context, req *velez_api.GetCouchdbInstanceCredentials_Request,
) (*velez_api.GetCouchdbInstanceCredentials_Response, error) {
	resp, err := i.couchdb.GetInstanceCredentials(ctx, req.GetName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) ListCouchdbDatabases(
	ctx context.Context, req *velez_api.ListCouchdbDatabases_Request,
) (*velez_api.ListCouchdbDatabases_Response, error) {
	resp, err := i.couchdb.ListDatabases(ctx, req.GetInstanceName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) CreateCouchdbDatabase(
	ctx context.Context, req *velez_api.CreateCouchdbDatabase_Request,
) (*velez_api.CreateCouchdbDatabase_Response, error) {
	resp, err := i.couchdb.CreateDatabase(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DeleteCouchdbDatabase(
	ctx context.Context, req *velez_api.DeleteCouchdbDatabase_Request,
) (*velez_api.DeleteCouchdbDatabase_Response, error) {
	resp, err := i.couchdb.DeleteDatabase(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
