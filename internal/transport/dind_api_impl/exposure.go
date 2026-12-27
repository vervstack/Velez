package dind_api_impl

import (
	"context"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
)

func (impl *Impl) ListDindContainers(
	ctx context.Context, req *pb.ListDindContainers_Request,
) (*pb.ListDindContainers_Response, error) {
	containers, err := impl.dindService.ListDindContainers(ctx, req.GetName(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.ListDindContainers_Response{Containers: containers}, nil
}

func (impl *Impl) GetDindCertificate(
	ctx context.Context, req *pb.GetDindCertificate_Request,
) (*pb.GetDindCertificate_Response, error) {
	view, err := impl.dindService.GetDindCertificate(ctx, req.GetName(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.GetDindCertificate_Response{
		HasCertificate: view.HasCertificate,
		SocketExposed:  view.SocketExposed,
		SocketHostPort: view.SocketHostPort,
		CaFingerprint:  view.CAFingerprint,
		CaPem:          view.CAPem,
	}
	if view.ExpiresAt != nil {
		response.ExpiresAt = timestamppb.New(*view.ExpiresAt)
	}

	return response, nil
}

func (impl *Impl) GetDindClientBundle(
	ctx context.Context, req *pb.GetDindClientBundle_Request,
) (*pb.GetDindClientBundle_Response, error) {
	view, err := impl.dindService.GetDindClientBundle(ctx, req.GetName(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return &pb.GetDindClientBundle_Response{
		CaPem: view.CAPem, CertPem: view.CertPem, KeyPem: view.KeyPem, DockerHost: view.DockerHost,
	}, nil
}

func (impl *Impl) CheckDindPorts(
	ctx context.Context, req *pb.CheckDindPorts_Request,
) (*pb.CheckDindPorts_Response, error) {
	response, err := impl.dindService.CheckDindPorts(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return response, nil
}

func (impl *Impl) IssueDindCertificate(
	ctx context.Context, req *pb.IssueDindCertificate_Request,
) (*pb.IssueDindCertificate_Response, error) {
	err := impl.dindService.IssueDindCertificate(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &pb.IssueDindCertificate_Response{EntityId: req.GetName(), Action: jobs.IssueDindCertificateAction}

	return out, nil
}

func (impl *Impl) UpdateDindPorts(
	ctx context.Context, req *pb.UpdateDindPorts_Request,
) (*pb.UpdateDindPorts_Response, error) {
	err := impl.dindService.UpdateDindPorts(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &pb.UpdateDindPorts_Response{EntityId: req.GetName(), Action: jobs.UpdateDindPortsAction}

	return out, nil
}

func (impl *Impl) SetDindSocketExposure(
	ctx context.Context, req *pb.SetDindSocketExposure_Request,
) (*pb.SetDindSocketExposure_Response, error) {
	err := impl.dindService.SetDindSocketExposure(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := &pb.SetDindSocketExposure_Response{EntityId: req.GetName(), Action: jobs.SetDindSocketExposureAction}

	return out, nil
}
