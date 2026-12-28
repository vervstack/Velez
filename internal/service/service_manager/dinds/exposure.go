package dinds

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/dindsupport"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func socketHostPortFromInspect(info container.InspectResponse) uint32 {
	if info.ContainerJSONBase != nil && info.HostConfig != nil {
		for _, binding := range info.HostConfig.PortBindings["2375/tcp"] {
			port, err := strconv.ParseUint(binding.HostPort, 10, 32)
			if err == nil && port > 0 {
				return uint32(port)
			}
		}
	}

	if info.NetworkSettings != nil {
		for _, binding := range info.NetworkSettings.Ports["2375/tcp"] {
			port, err := strconv.ParseUint(binding.HostPort, 10, 32)
			if err == nil && port > 0 {
				return uint32(port)
			}
		}
	}

	return 0
}

func publishedHostPortsFromInspect(info container.InspectResponse) []uint32 {
	if info.ContainerJSONBase == nil || info.HostConfig == nil {
		return nil
	}

	seen := map[uint32]bool{}

	var result []uint32

	for _, bindings := range info.HostConfig.PortBindings {
		for _, binding := range bindings {
			port, err := strconv.ParseUint(binding.HostPort, 10, 32)
			if err == nil && port > 0 && !seen[uint32(port)] {
				seen[uint32(port)] = true
				result = append(result, uint32(port))
			}
		}
	}

	return result
}
func (s *DindServiceImpl) CheckDindPorts(
	ctx context.Context, req *velez_api.CheckDindPorts_Request,
) (*velez_api.CheckDindPorts_Response, error) {
	requested, reason := domain.ExpandDindPorts(req.GetPortRanges(), req.SocketHostPort)
	if reason != "" {
		return &velez_api.CheckDindPorts_Response{Reason: reason}, nil
	}

	if req.SocketHostPort != nil {
		requested = append(requested, req.GetSocketHostPort())
	}

	rt, err := s.runtimes.Runtime(ctx, req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	occupied, err := rt.ListOccupiedPorts(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if req.GetExcludeDindName() != "" {
		info, found, inspectErr := rt.Inspect(ctx, req.GetExcludeDindName())
		if inspectErr != nil {
			return nil, rerrors.Wrap(inspectErr)
		}

		if found {
			occupied = subtractPorts(occupied, publishedHostPortsFromInspect(info))
		}
	}

	// Enumerate DinD containers directly so checking ports does not recursively call ListDinds.
	instances, err := s.dataStorage.DindInstances().ListDindInstances(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	names, err := s.serviceNameById(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var other []uint32

	for _, instance := range instances {
		name := names[instance.ServiceId]
		if name == "" || name == req.GetExcludeDindName() {
			continue
		}

		info, found, inspectErr := rt.Inspect(ctx, name)
		if inspectErr != nil {
			return nil, rerrors.Wrap(inspectErr)
		}

		if found {
			other = append(other, publishedHostPortsFromInspect(info)...)
		}
	}

	return &velez_api.CheckDindPorts_Response{OccupiedPorts: occupiedRequestedPorts(requested, occupied, other)}, nil
}
func formatDindContainerPorts(ports []container.Port) string {
	result := make([]string, 0, len(ports))

	for _, p := range ports {
		item := fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
		if p.PublicPort != 0 {
			if p.IP != "" {
				item = fmt.Sprintf("%s:%d->%s", p.IP, p.PublicPort, item)
			} else {
				item = fmt.Sprintf("%d->%s", p.PublicPort, item)
			}
		}

		result = append(result, item)
	}

	return strings.Join(result, ", ")
}
func (s *DindServiceImpl) ListDindContainers(
	ctx context.Context, name, environment string,
) ([]*velez_api.DindContainer, error) {
	rt, closer, err := s.runtimes.NestedRuntime(ctx, environment, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	defer func() { _ = closer.Close() }()

	req := &velez_api.ListSmerds_Request{Label: map[string]string{}}

	items, err := rt.ListContainers(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result := make([]*velez_api.DindContainer, 0, len(items))
	for _, item := range items {
		name := ""
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}

		view := &velez_api.DindContainer{
			Id: item.ID, Name: name, Image: item.Image, State: item.State,
			Status: item.Status, Ports: formatDindContainerPorts(item.Ports),
		}
		if item.Created > 0 {
			view.CreatedAt = timestamppb.New(time.Unix(item.Created, 0))
		}

		result = append(result, view)
	}

	return result, nil
}
func (s *DindServiceImpl) GetDindCertificate(
	ctx context.Context, name, environment string,
) (domain.DindCertificateView, error) {
	var result domain.DindCertificateView

	pki, found, err := dindsupport.ReadPKI(ctx, s.secretsStore, name)
	if err != nil {
		return result, rerrors.Wrap(err)
	}

	if found {
		expiry, expiryErr := dindsupport.CertExpiry(pki.ServerCertPEM)
		if expiryErr != nil {
			return result, rerrors.Wrap(expiryErr)
		}

		fingerprint, fingerprintErr := dindsupport.CAFingerprint(pki.CACertPEM)
		if fingerprintErr != nil {
			return result, rerrors.Wrap(fingerprintErr)
		}

		result.HasCertificate = true
		result.ExpiresAt = &expiry
		result.CAFingerprint = fingerprint
		result.CAPem = pki.CACertPEM
	}

	rt, err := s.runtimes.Runtime(ctx, environment)
	if err != nil {
		return result, rerrors.Wrap(err)
	}

	info, exists, err := rt.Inspect(ctx, name)
	if err != nil {
		return result, rerrors.Wrap(err)
	}

	if exists && info.Config != nil {
		result.SocketExposed, result.SocketHostPort, _ = domain.ParseDindExposureLabels(info.Config.Labels)
		if bound := socketHostPortFromInspect(info); result.SocketExposed && bound != 0 {
			result.SocketHostPort = bound
		}
	}

	return result, nil
}
func (s *DindServiceImpl) GetDindClientBundle(
	ctx context.Context, name, environment string,
) (domain.DindClientBundle, error) {
	var result domain.DindClientBundle

	pki, found, err := dindsupport.ReadPKI(ctx, s.secretsStore, name)
	if err != nil {
		return result, rerrors.Wrap(err)
	}

	if !found {
		return result, rerrors.Wrap(user_errors.ErrDindCertificateNotFound)
	}

	rt, err := s.runtimes.Runtime(ctx, environment)
	if err != nil {
		return result, rerrors.Wrap(err)
	}

	info, exists, err := rt.Inspect(ctx, name)
	if err != nil {
		return result, rerrors.Wrap(err)
	}

	var host uint32

	if exists && info.Config != nil {
		_, host, _ = domain.ParseDindExposureLabels(info.Config.Labels)
		if bound := socketHostPortFromInspect(info); bound != 0 {
			host = bound
		}
	}

	if host == 0 {
		host = 2375
	}

	result = domain.DindClientBundle{
		CAPem: pki.CACertPEM, CertPem: pki.ClientCertPEM, KeyPem: pki.ClientKeyPEM,
		DockerHost: "tcp://localhost:" + strconv.FormatUint(uint64(host), 10),
	}

	return result, nil
}
