package jobs

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
)

const (
	defaultProbeTimeout = 5 * time.Second
	probeExecInterval   = 100 * time.Millisecond
)

var (
	errProbeExecExit          = errors.New("readiness exec failed")
	errProbeHttpStatus        = errors.New("HTTP readiness returned unexpected status")
	errProbeHttpStatusMissing = errors.New("HTTP readiness probe expected status is required")
	errProbeUnsupported       = errors.New("unsupported readiness probe")
	errProbeNetworkMissing    = errors.New("container has no network settings")
	errProbeIpMissing         = errors.New("container has no network IP")
)

type probeGateJob struct {
	dockerAPI           client.APIClient
	req                 smerdRequestAccessor
	ctx                 containerIDAccessor
	preserveReplacement *bool
}

func (j *probeGateJob) Do(ctx context.Context) error {
	info, err := j.dockerAPI.ContainerInspect(ctx, j.ctx.GetContainerId())
	if err != nil {
		return rerrors.Wrap(err, "inspecting replacement for readiness probe")
	}

	var labels map[string]string

	if info.Config != nil {
		labels = info.Config.Labels
	}

	probe, err := resolveReadinessProbe(j.req.GetRequest().GetReadinessProbe(), labels)
	if err != nil {
		*j.preserveReplacement = true

		return rerrors.Wrap(err, "reading readiness probe")
	}

	if probe == nil {
		return nil
	}

	err = probes.Validate(probe)
	if err != nil {
		*j.preserveReplacement = true

		return rerrors.Wrap(err, "invalid readiness probe")
	}

	retries := probe.GetRetries()
	if retries == 0 {
		retries = 1
	}

	for attempt := range retries {
		if attempt > 0 {
			timer := time.NewTimer(time.Duration(probe.GetIntervalSecond()) * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()

				*j.preserveReplacement = true

				return rerrors.Wrap(ctx.Err(), "readiness probe canceled")
			case <-timer.C:
			}
		}

		timeout := time.Duration(probe.GetTimeoutSecond()) * time.Second

		if timeout == 0 {
			timeout = defaultProbeTimeout
		}

		attemptCtx, cancel := context.WithTimeout(ctx, timeout)

		err = j.check(attemptCtx, info, probe)

		cancel()

		if err == nil {
			return nil
		}
	}

	*j.preserveReplacement = true

	return rerrors.Wrap(err, "readiness probe retries exhausted")
}

func (j *probeGateJob) OnFailure() {
	*j.preserveReplacement = true
}

func (j *probeGateJob) check(ctx context.Context, info container.InspectResponse, probe *velez_api.Probe) error {
	switch target := probe.GetTarget().(type) {
	case *velez_api.Probe_ExecTarget_:
		return j.checkExec(ctx, info.ID, target.ExecTarget)
	case *velez_api.Probe_HttpTarget_:
		return checkHttpProbe(ctx, info, target.HttpTarget)
	case *velez_api.Probe_TcpTarget_:
		return checkTcpProbe(ctx, info, target.TcpTarget)
	}

	return rerrors.Wrap(errProbeUnsupported)
}

func (j *probeGateJob) checkExec(ctx context.Context, containerId string, target *velez_api.Probe_ExecTarget) error {
	options := container.ExecOptions{Cmd: []string{"/bin/sh", "-c", target.GetCommand()}}

	created, err := j.dockerAPI.ContainerExecCreate(ctx, containerId, options)
	if err != nil {
		return rerrors.Wrap(err, "creating readiness exec")
	}

	err = j.dockerAPI.ContainerExecStart(ctx, created.ID, container.ExecStartOptions{})
	if err != nil {
		return rerrors.Wrap(err, "starting readiness exec")
	}

	for {
		result, inspectErr := j.dockerAPI.ContainerExecInspect(ctx, created.ID)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr, "inspecting readiness exec")
		}

		if !result.Running {
			if result.ExitCode != 0 {
				return rerrors.Wrapf(errProbeExecExit, "exit status %d", result.ExitCode)
			}

			return nil
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(ctx.Err())
		case <-time.After(probeExecInterval):
		}
	}
}

func checkHttpProbe(ctx context.Context, info container.InspectResponse, target *velez_api.Probe_HttpTarget) error {
	ip, err := probeContainerIp(info)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if target.GetExpectedStatus() == 0 {
		return rerrors.Wrap(errProbeHttpStatusMissing)
	}

	u := url.URL{Scheme: "http", Host: net.JoinHostPort(ip, "80"), Path: target.GetPath()}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return rerrors.Wrap(err, "creating readiness request")
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return rerrors.Wrap(err, "HTTP readiness request")
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != int(target.GetExpectedStatus()) {
		return rerrors.Wrapf(errProbeHttpStatus, "got %d, expected %d", response.StatusCode, target.GetExpectedStatus())
	}

	return nil
}

func checkTcpProbe(ctx context.Context, info container.InspectResponse, target *velez_api.Probe_TcpTarget) error {
	ip, err := probeContainerIp(info)
	if err != nil {
		return rerrors.Wrap(err)
	}

	dialer := net.Dialer{}

	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(int(target.GetPort()))))
	if err != nil {
		return rerrors.Wrap(err, "TCP readiness connection")
	}

	err = conn.Close()
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func probeContainerIp(info container.InspectResponse) (string, error) {
	if info.NetworkSettings == nil {
		return "", rerrors.Wrap(errProbeNetworkMissing)
	}

	if info.HostConfig != nil {
		primary := info.NetworkSettings.Networks[string(info.HostConfig.NetworkMode)]
		if primary != nil && primary.IPAddress != "" {
			return primary.IPAddress, nil
		}
	}

	names := make([]string, 0, len(info.NetworkSettings.Networks))
	for name := range info.NetworkSettings.Networks {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		endpoint := info.NetworkSettings.Networks[name]
		if endpoint != nil && endpoint.IPAddress != "" {
			return endpoint.IPAddress, nil
		}
	}

	return "", rerrors.Wrap(errProbeIpMissing)
}

func resolveReadinessProbe(requestProbe *velez_api.Probe, labels map[string]string) (*velez_api.Probe, error) {
	if requestProbe != nil {
		return requestProbe, nil
	}

	probe, err := probes.Unpack(labels, probes.ReadinessLabel)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return probe, nil
}
