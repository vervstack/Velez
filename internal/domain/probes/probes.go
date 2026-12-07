package probes

import (
	"strings"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/encoding/protojson"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	LivenessLabel  = "velez.probe.liveness"
	ReadinessLabel = "velez.probe.readiness"
)

var (
	errInvalidInterval = rerrors.New("probe interval must be greater than zero")
	errInvalidHttp     = rerrors.New("invalid HTTP probe")
	errInvalidExec     = rerrors.New("invalid exec probe")
	errInvalidTcp      = rerrors.New("invalid TCP probe")
	errMissingTarget   = rerrors.New("probe target is required")
)

func Validate(probe *velez_api.Probe) error {
	if probe == nil {
		return nil
	}

	if probe.GetIntervalSecond() == 0 {
		return rerrors.Wrap(errInvalidInterval)
	}

	switch target := probe.GetTarget().(type) {
	case *velez_api.Probe_HttpTarget_:
		if probe.GetType() != velez_api.Probe_HTTP || target.HttpTarget == nil ||
			strings.TrimSpace(target.HttpTarget.GetPath()) == "" {
			return rerrors.Wrap(errInvalidHttp)
		}
	case *velez_api.Probe_ExecTarget_:
		if probe.GetType() != velez_api.Probe_EXEC || target.ExecTarget == nil ||
			strings.TrimSpace(target.ExecTarget.GetCommand()) == "" {
			return rerrors.Wrap(errInvalidExec)
		}
	case *velez_api.Probe_TcpTarget_:
		if probe.GetType() != velez_api.Probe_TCP || target.TcpTarget == nil ||
			target.TcpTarget.GetPort() == 0 || target.TcpTarget.GetPort() > 65535 {
			return rerrors.Wrap(errInvalidTcp)
		}
	default:
		return rerrors.Wrap(errMissingTarget)
	}

	return nil
}

func Pack(labels map[string]string, liveness, readiness *velez_api.Probe) error {
	for key, probe := range map[string]*velez_api.Probe{LivenessLabel: liveness, ReadinessLabel: readiness} {
		if probe == nil {
			continue
		}

		err := Validate(probe)
		if err != nil {
			return rerrors.Wrap(err)
		}

		data, err := protojson.Marshal(probe)
		if err != nil {
			return rerrors.Wrap(err)
		}

		labels[key] = string(data)
	}

	return nil
}

func Unpack(labels map[string]string, key string) (*velez_api.Probe, error) {
	data := labels[key]
	if data == "" {
		return nil, nil
	}

	probe := &velez_api.Probe{}

	err := protojson.Unmarshal([]byte(data), probe)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = Validate(probe)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return probe, nil
}
