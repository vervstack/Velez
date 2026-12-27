package dinds

import (
	"context"
	"fmt"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (s *DindServiceImpl) validateReconfigurePorts(ctx context.Context, req *velez_api.CheckDindPorts_Request) error {
	resp, err := s.CheckDindPorts(ctx, req)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if resp.GetReason() != "" {
		return rerrors.Wrap(user_errors.New(resp.GetReason()))
	}

	if len(resp.GetOccupiedPorts()) > 0 {
		return rerrors.Wrap(user_errors.New(fmt.Sprintf("port %v is already occupied on host", resp.GetOccupiedPorts())))
	}

	return nil
}

func (s *DindServiceImpl) IssueDindCertificate(ctx context.Context, req *velez_api.IssueDindCertificate_Request) error {
	if req.GetEnableSocketExposure() {
		if req.GetSocketHostPort() == 0 {
			return rerrors.Wrap(user_errors.New("socket_host_port is required when socket exposure is enabled"))
		}

		checkReq := &velez_api.CheckDindPorts_Request{
			SocketHostPort:  req.SocketHostPort,
			ExcludeDindName: req.GetName(),
			Environment:     req.Environment,
		}

		err := s.validateReconfigurePorts(ctx, checkReq)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	payload := &velez_api.IssueDindCertificateTaskPayload{
		Name:                 req.GetName(),
		Environment:          req.Environment,
		DnsNames:             req.GetDnsNames(),
		EnableSocketExposure: req.GetEnableSocketExposure(),
		SocketHostPort:       req.SocketHostPort,
	}

	_, err := s.jobsEngine.EnqueueReplacing(ctx, req.GetName(), jobs.IssueDindCertificateAction, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *DindServiceImpl) UpdateDindPorts(ctx context.Context, req *velez_api.UpdateDindPorts_Request) error {
	checkReq := &velez_api.CheckDindPorts_Request{
		PortRanges:      req.GetPortRanges(),
		ExcludeDindName: req.GetName(),
		Environment:     req.Environment,
	}

	err := s.validateReconfigurePorts(ctx, checkReq)
	if err != nil {
		return rerrors.Wrap(err)
	}

	payload := &velez_api.UpdateDindPortsTaskPayload{
		Name:        req.GetName(),
		Environment: req.Environment,
		PortRanges:  req.GetPortRanges(),
	}

	_, err = s.jobsEngine.EnqueueReplacing(ctx, req.GetName(), jobs.UpdateDindPortsAction, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *DindServiceImpl) SetDindSocketExposure(
	ctx context.Context, req *velez_api.SetDindSocketExposure_Request,
) error {
	if req.GetExposeSocket() {
		if req.GetSocketHostPort() == 0 {
			return rerrors.Wrap(user_errors.New("socket_host_port is required when socket exposure is enabled"))
		}

		checkReq := &velez_api.CheckDindPorts_Request{
			SocketHostPort:  req.SocketHostPort,
			ExcludeDindName: req.GetName(),
			Environment:     req.Environment,
		}

		err := s.validateReconfigurePorts(ctx, checkReq)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	payload := &velez_api.SetDindSocketExposureTaskPayload{
		Name:           req.GetName(),
		Environment:    req.Environment,
		ExposeSocket:   req.GetExposeSocket(),
		SocketHostPort: req.SocketHostPort,
	}

	_, err := s.jobsEngine.EnqueueReplacing(ctx, req.GetName(), jobs.SetDindSocketExposureAction, payload)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
