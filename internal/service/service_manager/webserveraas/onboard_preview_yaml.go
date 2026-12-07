package webserveraas

import (
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
)

const (
	// previewYamlVersion mirrors the builtin descriptors' vervonomicon.yaml.
	previewYamlVersion = "1"

	// dockerHealthcheckShell lives in onboard_preview.go; cpuNano and bytesInMb
	// convert docker resource units into the vervonomicon sizing units.
	cpuNano   = 1e9
	bytesInMb = 1 << 20
)

// onboardPreviewTargetYaml renders the vervonomicon YAML the onboarding will
// persist, built from the same inspected-container data the register/upsert
// flow stores (registeredContainerSpec) plus the probes from the preview
// request, and marshalled through the resolved-yaml rendering path. Read-only
// with respect to both the container and storage.
func onboardPreviewTargetYaml(
	info container.InspectResponse, req *pb.GetOnboardPreview_Request, serviceName, environment string,
) (string, error) {
	app := verv.App{Image: info.Config.Image}

	if len(info.Config.Cmd) > 0 {
		app.Command = strings.Join(info.Config.Cmd, " ")
	}

	app.Ports = previewYamlPorts(info)
	app.Env = previewYamlEnv(info.Config.Env)
	app.Labels = previewYamlLabels(info.Config.Labels)
	app.Volumes = previewYamlVolumes(info.Mounts)
	app.Restart, app.RestartFailureCount = previewYamlRestart(info.HostConfig.RestartPolicy)

	if healthcheck := previewYamlHealthcheck(info.Config.Healthcheck); healthcheck != nil {
		app.Healthcheck = *healthcheck
	}

	app.Resources = previewYamlSizing(info.HostConfig.Resources)
	app.LivenessProbe = previewYamlProbe(req.GetLivenessProbe())
	app.ReadinessProbe = previewYamlProbe(req.GetReadinessProbe())

	descriptor := verv.Descriptor{
		Index:       verv.Index{Version: previewYamlVersion, Service: verv.Service{Name: serviceName}},
		Deployment:  verv.Deployment{App: app},
		Environment: environment,
	}

	raw, err := vervonomicon.MarshalResolvedYaml(descriptor)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return string(raw), nil
}

func previewYamlPorts(info container.InspectResponse) []verv.Port {
	ports := info.HostConfig.PortBindings
	if info.NetworkSettings != nil && len(info.NetworkSettings.Ports) > 0 {
		ports = info.NetworkSettings.Ports
	}

	out := make([]verv.Port, 0, len(ports))

	for _, port := range keys(ports) {
		number, err := strconv.Atoi(strings.Split(string(port), "/")[0])
		if err != nil {
			continue
		}

		item := verv.Port{Port: number, Protocol: verv.Protocol(strings.TrimPrefix(string(port), strconv.Itoa(number)+"/"))}

		for _, binding := range ports[port] {
			if binding.HostPort == "" {
				continue
			}

			exposed, err := strconv.Atoi(binding.HostPort)
			if err != nil {
				continue
			}

			item.ExposeTo = exposed

			break
		}

		out = append(out, item)
	}

	return out
}

func previewYamlEnv(env []string) map[string]string {
	out := make(map[string]string, len(env))

	for _, entry := range env {
		key, value, found := strings.Cut(entry, "=")
		if !found {
			continue
		}

		out[key] = value
	}

	return out
}

func previewYamlLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))

	for key, value := range labels {
		if strings.HasPrefix(key, "tsdproxy.") || strings.HasPrefix(key, "com.docker.compose.") ||
			key == probes.LivenessLabel || key == probes.ReadinessLabel {
			continue
		}

		out[key] = value
	}

	return out
}

func previewYamlVolumes(points []container.MountPoint) []verv.VolumeMount {
	out := make([]verv.VolumeMount, 0, len(points))

	for _, point := range points {
		if point.Type != mount.TypeVolume {
			continue
		}

		out = append(out, verv.VolumeMount{
			Name: point.Name, Path: point.Destination, IsReadOnly: !point.RW,
		})
	}

	return out
}

func previewYamlRestart(policy container.RestartPolicy) (verv.RestartPolicy, int) {
	switch policy.Name {
	case container.RestartPolicyAlways:
		return verv.RestartPolicyAlways, 0
	case container.RestartPolicyUnlessStopped:
		return verv.RestartPolicyUnlessStopped, 0
	case container.RestartPolicyOnFailure:
		return verv.RestartPolicyOnFailure, policy.MaximumRetryCount
	default:
		return verv.RestartPolicyNo, 0
	}
}

func previewYamlHealthcheck(hc *container.HealthConfig) *verv.Healthcheck {
	if hc == nil || len(hc.Test) == 0 {
		return nil
	}

	out := &verv.Healthcheck{
		IntervalSecond: int(hc.Interval / time.Second),
		TimeoutSecond:  int(hc.Timeout / time.Second),
		Retries:        hc.Retries,
	}

	if hc.Test[0] == dockerHealthcheckShell {
		out.Command = strings.Join(hc.Test[1:], " ")
	} else {
		out.Exec = hc.Test
	}

	return out
}

func previewYamlSizing(limits container.Resources) verv.Sizing {
	return verv.Sizing{
		Cpu:          float64(limits.NanoCPUs) / cpuNano,
		RamMb:        limits.Memory / bytesInMb,
		MemorySwapMb: limits.MemorySwap / bytesInMb,
	}
}

func previewYamlProbe(probe *pb.Probe) *verv.Probe {
	if probe == nil {
		return nil
	}

	out := &verv.Probe{
		IntervalSecond: probe.GetIntervalSecond(),
		TimeoutSecond:  probe.GetTimeoutSecond(),
		Retries:        probe.GetRetries(),
	}

	switch probe.GetType() {
	case pb.Probe_EXEC:
		out.Type = "exec"
		out.ExecTarget = &verv.ProbeExecTarget{Command: probe.GetExecTarget().GetCommand()}
	case pb.Probe_TCP:
		out.Type = "tcp"
		out.TcpTarget = &verv.ProbeTcpTarget{Port: probe.GetTcpTarget().GetPort()}
	default:
		out.Type = "http"
		out.HttpTarget = &verv.ProbeHttpTarget{
			Path: probe.GetHttpTarget().GetPath(), ExpectedStatus: probe.GetHttpTarget().GetExpectedStatus(),
		}
	}

	return out
}
