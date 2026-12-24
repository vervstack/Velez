package webserver_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"
	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
)

func (impl *Impl) EnableAcmeCerts(
	ctx context.Context, req *pb.EnableAcmeCerts_Request,
) (*pb.EnableAcmeCerts_Response, error) {
	name, err := impl.webServerService.EnableAcmeCerts(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.EnableAcmeCerts_Response{CronName: name}, nil
}

func (impl *Impl) DisableAcmeCerts(
	ctx context.Context, req *pb.DisableAcmeCerts_Request,
) (*pb.DisableAcmeCerts_Response, error) {
	err := impl.webServerService.DisableAcmeCerts(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.DisableAcmeCerts_Response{}, nil
}

func (impl *Impl) EnableAcmeDnsCerts(
	ctx context.Context, req *pb.EnableAcmeDnsCerts_Request,
) (*pb.EnableAcmeDnsCerts_Response, error) {
	name, directory, err := impl.webServerService.EnableAcmeDnsCerts(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.EnableAcmeDnsCerts_Response{CronName: name, CertDirectory: directory}, nil
}
