package vervonomicon

import (
	"context"
	"maps"
	"strconv"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/domain/probes"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/public_api_guard"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	defaultMetricsScrapePath = "/metrics"
)

// ResolveRequest turns a fully merged Descriptor into the CreateSmerd.Request
// Velez launches from, per docs/features/vervonomicon.md's "Mapping onto
// CreateSmerd.Request" table. Only the primary app container is resolved
// here - resources[] provisioning and ingress are later waves' concern, not
// this one.
//
// deployEnvironment is the deploy's target environment (CreateDeploy_Request
// .environment) - it always wins, and always lands on the result's
// Environment field, never the Env map (that's app.env - container
// environment variables, a different thing entirely).
//
// requestImage is the image named on the deploy request itself (e.g.
// CreateDeploy_Request_FromVervonomicon.image). Per the spec, app.image is
// normally empty and exists only for the repo/pushed sources; a deploy
// request's image always wins when both are present.
func (r *BoxResolver) ResolveRequest(
	ctx context.Context, descriptor verv.Descriptor, deployEnvironment, requestImage string,
) (*velez_api.CreateSmerd_Request, error) {
	app := descriptor.Deployment.App

	sizing, err := r.ResolveApp(ctx, app, descriptor.Index.Box)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	liveness, err := resolveProbe(app.LivenessProbe)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	readiness, err := resolveProbe(app.ReadinessProbe)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	request := &velez_api.CreateSmerd_Request{
		Name:                descriptor.Index.Service.Name,
		Repo:                optionalString(descriptor.Index.Service.Repo),
		ImageName:           resolveImage(app.Image, requestImage),
		Command:             optionalString(app.Command),
		Settings:            resolveSettings(app),
		Env:                 app.Env,
		Healthcheck:         resolveHealthcheck(app.Healthcheck),
		LivenessProbe:       liveness,
		ReadinessProbe:      readiness,
		Labels:              resolveLabels(app, descriptor.Index.Service.Tags),
		UseImagePorts:       app.UseImagePorts,
		AutoUpgrade:         app.AutoUpgrade,
		Restart:             resolveRestart(app.Restart, app.RestartFailureCount),
		Hardware:            resolveHardware(sizing),
		IsDeclarativeDeploy: true,
		Environment:         deployEnvironment,
	}

	err = public_api_guard.ValidateCreateSmerdRequest(request)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return request, nil
}

// resolveImage implements "a deploy request's image always wins": the
// request's image is used whenever it's set, and app.image (normally empty,
// present only for the repo/pushed sources) is the fallback.
func resolveImage(descriptorImage, requestImage string) string {
	if requestImage != "" {
		return requestImage
	}

	return descriptorImage
}

// resolveLabels merges app.labels with one verv.tag.<tag> entry per
// service.tags entry. Keys collide in app.labels' favor is not a concern the
// spec addresses; map iteration order means either could win on an actual
// key clash between a tag and a hand-written label, which is expected to
// never happen in practice (tags and labels are different vocabularies).
func resolveLabels(app verv.App, tags []string) map[string]string {
	if len(app.Labels) == 0 && len(tags) == 0 && !appHasObservabilityPorts(app) {
		return nil
	}

	result := make(map[string]string, len(app.Labels)+len(tags))
	maps.Copy(result, app.Labels)

	for _, port := range app.Ports {
		if port.Metrics && port.Port > 0 {
			result[labels.MetricsPortLabel] = strconv.Itoa(port.Port)

			metricsPath := port.MetricsPath
			if metricsPath == "" {
				metricsPath = defaultMetricsScrapePath
			}

			result[labels.MetricsPathLabel] = metricsPath
		}
	}

	if app.OtelPort > 0 {
		result[labels.OtelPortLabel] = strconv.Itoa(app.OtelPort)
	}

	for _, tag := range tags {
		result[labels.TagLabelPrefix+tag] = labels.TagLabelValue
	}

	return result
}

func resolveSettings(app verv.App) *velez_api.Container_Settings {
	ports := resolvePorts(app.Ports)
	volumes := resolveVolumes(app.Volumes)

	if len(ports) == 0 && len(volumes) == 0 {
		return nil
	}

	settings := &velez_api.Container_Settings{
		Ports:   ports,
		Volumes: volumes,
	}

	return settings
}

func resolvePorts(ports []verv.Port) []*velez_api.Port {
	if len(ports) == 0 {
		return nil
	}

	out := make([]*velez_api.Port, len(ports))

	for i, p := range ports {
		port := &velez_api.Port{
			ServicePortNumber: uint32(p.Port),
			Protocol:          resolveProtocol(p.Protocol),
		}

		if p.ExposeTo != 0 {
			exposedTo := uint32(p.ExposeTo)

			port.ExposedTo = &exposedTo
		}

		out[i] = port
	}

	return out
}

// resolveProtocol defaults an unset protocol to tcp - the descriptor's own
// examples always set it explicitly, but the field is optional and tcp is
// the sane default for a published port.
func resolveProtocol(protocol verv.Protocol) velez_api.Port_Protocol {
	switch protocol {
	case verv.ProtocolUdp:
		return velez_api.Port_udp
	case verv.ProtocolTcp:
		return velez_api.Port_tcp
	default:
		return velez_api.Port_tcp
	}
}

func resolveVolumes(volumes []verv.VolumeMount) []*velez_api.Volume {
	if len(volumes) == 0 {
		return nil
	}

	out := make([]*velez_api.Volume, len(volumes))

	for i, v := range volumes {
		out[i] = &velez_api.Volume{
			VolumeName:    v.Name,
			ContainerPath: v.Path,
			Subpath:       optionalString(v.Subpath),
			IsReadOnly:    v.IsReadOnly,
		}
	}

	return out
}

func resolveHealthcheck(hc verv.Healthcheck) *velez_api.Container_Healthcheck {
	isEmpty := hc.Command == "" &&
		len(hc.Exec) == 0 &&
		hc.IntervalSecond == 0 &&
		hc.TimeoutSecond == 0 &&
		hc.Retries == 0
	if isEmpty {
		return nil
	}

	out := &velez_api.Container_Healthcheck{
		Command:        optionalString(hc.Command),
		Exec:           hc.Exec,
		IntervalSecond: uint32(hc.IntervalSecond),
		Retries:        uint32(hc.Retries),
	}

	if hc.TimeoutSecond != 0 {
		timeout := uint32(hc.TimeoutSecond)

		out.TimeoutSecond = &timeout
	}

	return out
}

// resolveRestart returns nil when the descriptor never set a restart policy
// at all, so CreateSmerd's own default applies unchanged.
func resolveRestart(restart verv.RestartPolicy, failureCount int) *velez_api.RestartPolicy {
	if restart == "" {
		return nil
	}

	out := &velez_api.RestartPolicy{
		Type: resolveRestartType(restart),
	}

	if restart == verv.RestartPolicyOnFailure && failureCount != 0 {
		count := uint32(failureCount)

		out.FailureCount = &count
	}

	return out
}

func resolveRestartType(restart verv.RestartPolicy) velez_api.RestartPolicyType {
	switch restart {
	case verv.RestartPolicyNo:
		return velez_api.RestartPolicyType_no
	case verv.RestartPolicyAlways:
		return velez_api.RestartPolicyType_always
	case verv.RestartPolicyOnFailure:
		return velez_api.RestartPolicyType_on_failure
	case verv.RestartPolicyUnlessStopped:
		return velez_api.RestartPolicyType_unless_stopped
	default:
		return velez_api.RestartPolicyType_unless_stopped
	}
}

func resolveHardware(sizing verv.Sizing) *velez_api.Container_Hardware {
	if sizing == (verv.Sizing{}) {
		return nil
	}

	out := &velez_api.Container_Hardware{}

	if sizing.Cpu != 0 {
		cpu := float32(sizing.Cpu)

		out.Cpu = &cpu
	}

	if sizing.RamMb != 0 {
		ramMb := uint32(sizing.RamMb)

		out.RamMb = &ramMb
	}

	if sizing.MemorySwapMb != 0 {
		swapMb := uint32(sizing.MemorySwapMb)

		out.MemorySwapMb = &swapMb
	}

	return out
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func resolveProbe(in *verv.Probe) (*velez_api.Probe, error) {
	if in == nil {
		return nil, nil
	}

	out := &velez_api.Probe{IntervalSecond: in.IntervalSecond, TimeoutSecond: in.TimeoutSecond, Retries: in.Retries}
	switch strings.ToLower(in.Type) {
	case "http":
		out.Type = velez_api.Probe_HTTP
		if in.HttpTarget != nil {
			out.Target = &velez_api.Probe_HttpTarget_{HttpTarget: &velez_api.Probe_HttpTarget{
				Path: in.HttpTarget.Path, ExpectedStatus: in.HttpTarget.ExpectedStatus,
			}}
		}
	case "exec":
		out.Type = velez_api.Probe_EXEC
		if in.ExecTarget != nil {
			out.Target = &velez_api.Probe_ExecTarget_{ExecTarget: &velez_api.Probe_ExecTarget{Command: in.ExecTarget.Command}}
		}
	case "tcp":
		out.Type = velez_api.Probe_TCP
		if in.TcpTarget != nil {
			out.Target = &velez_api.Probe_TcpTarget_{TcpTarget: &velez_api.Probe_TcpTarget{Port: in.TcpTarget.Port}}
		}
	default:
		return nil, rerrors.Wrap(user_errors.New("invalid probe type"), in.Type)
	}

	err := probes.Validate(out)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return out, nil
}

func appHasObservabilityPorts(app verv.App) bool {
	if app.OtelPort > 0 {
		return true
	}

	for _, port := range app.Ports {
		if port.Metrics {
			return true
		}
	}

	return false
}
