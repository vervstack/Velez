package couchdb_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func (i *Impl) SetupCouchdbReplication(
	ctx context.Context, req *velez_api.SetupCouchdbReplication_Request,
) (*velez_api.SetupCouchdbReplication_Response, error) {
	resp, err := i.couchdb.SetupCouchdbReplication(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) GetCouchdbReplicationStatus(
	ctx context.Context, req *velez_api.GetCouchdbReplicationStatus_Request,
) (*velez_api.GetCouchdbReplicationStatus_Response, error) {
	svcReq := &velez_api.GetCouchdbReplicationStatus_Request{TargetInstance: req.GetTargetInstance()}

	resp, err := i.couchdb.GetCouchdbReplicationStatus(ctx, svcReq)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}

func (i *Impl) DeleteCouchdbReplication(
	ctx context.Context, req *velez_api.DeleteCouchdbReplication_Request,
) (*velez_api.DeleteCouchdbReplication_Response, error) {
	resp, err := i.couchdb.DeleteCouchdbReplication(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return resp, nil
}
