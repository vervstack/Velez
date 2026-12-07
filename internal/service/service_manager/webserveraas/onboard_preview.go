package webserveraas

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/probes"
	"go.vervstack.ru/Velez/internal/jobs"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (s *Service) GetOnboardPreview(
	ctx context.Context, req *pb.GetOnboardPreview_Request,
) (*pb.GetOnboardPreview_Response, error) {
	environment, err := environments.Resolve(ctx, s.dataStorage.Environments(), req.GetEnvironment())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	runtime, err := s.runtimes.Runtime(ctx, environment.Name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	info, found, err := runtime.InspectAny(ctx, req.GetContainerName())
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !found || strings.TrimPrefix(info.Name, "/") != req.GetContainerName() {
		return nil, rerrors.Wrap(user_errors.ErrRegisterContainerNotFound, req.GetContainerName())
	}

	err = jobs.ValidateWebServerSource(info)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !s.dataStorage.IsStatefull() && info.HostConfig.AutoRemove {
		return nil, user_errors.New("cannot replace an auto-remove container: " + req.GetContainerName())
	}

	containers, err := runtime.ListAllContainers(ctx, 0)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !s.dataStorage.IsStatefull() {
		for _, candidate := range containers {
			if !isPreviewSharer(info, candidate) {
				continue
			}

			ref := strings.TrimPrefix(candidate.HostConfig.NetworkMode, "container:")
			if ref == strings.TrimPrefix(info.Name, "/") {
				continue
			}

			sharer, exists, inspectErr := runtime.InspectAny(ctx, candidate.ID)
			if inspectErr != nil {
				return nil, rerrors.Wrap(inspectErr)
			}

			if exists && sharer.HostConfig != nil && sharer.HostConfig.AutoRemove {
				name := strings.TrimPrefix(sharer.Name, "/")

				return nil, user_errors.New("cannot replace an auto-remove container: " + name)
			}
		}
	}

	blocks := onboardPreviewBlocks(info, containers, s.dataStorage.IsStatefull())

	blocks, err = previewProbeOverrides(blocks, req)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	targetYaml, err := onboardPreviewTargetYaml(
		info, req, strings.TrimPrefix(info.Name, "/"), environment.Name,
	)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	response := &pb.GetOnboardPreview_Response{Blocks: blocks, TargetYaml: targetYaml}

	return response, nil
}

const (
	// dockerHealthcheckShell is the docker healthcheck Test prefix for shell form.
	dockerHealthcheckShell = "CMD-SHELL"
)

type previewAdder func(kind, title, summary, vervPath, jsonPath string, status pb.OnboardPreviewStatus)

func onboardPreviewBlocks(
	info container.InspectResponse, containers []container.Summary, isStateful bool,
) []*pb.OnboardPreviewBlock {
	var blocks []*pb.OnboardPreviewBlock

	add := func(kind, title, summary, vervPath, jsonPath string, status pb.OnboardPreviewStatus) {
		block := &pb.OnboardPreviewBlock{
			Kind: kind, Title: title, Summary: summary, Status: status, FieldPath: vervPath,
			ContainerJsonPath: jsonPath,
		}

		blocks = append(blocks, block)
	}
	addPreviewCommand(info, isStateful, add)
	addPreviewNetworking(info, isStateful, add)
	addPreviewLabels(info, isStateful, add)
	addPreviewSidecarsAndResources(info, containers, isStateful, add)

	return blocks
}

func addPreviewCommand(info container.InspectResponse, isStateful bool, add previewAdder) {
	mapped := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED
	kept := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE
	unsupported := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED

	add("image", "Image", info.Config.Image, "app.image", "Config.Image", mapped)

	if len(info.Config.Cmd) > 0 {
		status, path := mapped, "app.command"
		if isStateful {
			status, path = unsupported, ""
		}

		add("command", "Command", strings.Join(info.Config.Cmd, " "), path, "Config.Cmd", status)
	}

	if len(info.Config.Entrypoint) > 0 {
		status := kept
		if isStateful {
			status = unsupported
		}

		add("entrypoint", "Entrypoint", strings.Join(info.Config.Entrypoint, " "), "", "Config.Entrypoint", status)
	}
}

func addPreviewNetworking(info container.InspectResponse, isStateful bool, add previewAdder) {
	mapped := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED
	kept := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE
	unsupported := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED

	ports := info.HostConfig.PortBindings
	if info.NetworkSettings != nil && len(info.NetworkSettings.Ports) > 0 {
		ports = info.NetworkSettings.Ports
	}

	for _, port := range keys(ports) {
		for _, binding := range ports[port] {
			summary := binding.HostPort + " -> " + string(port)
			status, path := mapped, "app.ports"

			if binding.HostIP != "" && binding.HostIP != "0.0.0.0" && binding.HostIP != "::" {
				summary = binding.HostIP + ":" + summary

				if isStateful {
					status, path = unsupported, ""
				}
			}

			add("ports", "Published port", summary, path,
				fmt.Sprintf("HostConfig.PortBindings.%q", string(port)), status)
		}
	}

	for _, env := range info.Config.Env {
		add("env", "Environment", env, "app.env", "Config.Env", mapped)
	}

	for _, point := range info.Mounts {
		source := point.Source
		if point.Type == mount.TypeVolume {
			source = point.Name
		}

		status, path := kept, ""
		if point.Type == mount.TypeVolume {
			status, path = mapped, "app.volumes"
		}

		add("volumes", "Mount", source+":"+point.Destination, path, "Mounts", status)

		addPreviewMountOptions(point, isStateful, add)
	}

	if info.NetworkSettings != nil {
		for _, name := range keys(info.NetworkSettings.Networks) {
			status := kept
			if isStateful {
				status = unsupported
			}

			add("networks", "Network", name, "", fmt.Sprintf("NetworkSettings.Networks.%q", name), status)
		}
	}

	restart := string(info.HostConfig.RestartPolicy.Name)
	if restart == "" {
		restart = "no"
	}

	if info.HostConfig.RestartPolicy.MaximumRetryCount > 0 {
		restart += fmt.Sprintf(" (%d retries)", info.HostConfig.RestartPolicy.MaximumRetryCount)
	}

	add("restart", "Restart policy", restart, "app.restart", "HostConfig.RestartPolicy.Name", mapped)
}

func addPreviewLabels(info container.InspectResponse, isStateful bool, add previewAdder) {
	mapped := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED
	kept := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE
	unsupported := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED

	hasCompose := false

	for _, key := range keys(info.Config.Labels) {
		value := info.Config.Labels[key]
		if strings.HasPrefix(key, "com.docker.compose.") {
			hasCompose = true
		}

		if key == probes.LivenessLabel || key == probes.ReadinessLabel {
			path := previewLivenessPath
			if key == probes.ReadinessLabel {
				path = previewReadinessPath
			}

			title := path
			status := mapped

			if isStateful {
				status, path = unsupported, ""
			}

			add(previewProbeKind, title, value, path, fmt.Sprintf("Config.Labels.%q", key), status)

			continue
		}

		status, path := mapped, "app.labels"
		if strings.HasPrefix(key, "tsdproxy.") || strings.HasPrefix(key, "com.docker.compose.") {
			status, path = kept, ""
		}

		add("labels", "Label", key+"="+value, path, fmt.Sprintf("Config.Labels.%q", key), status)
	}

	if hasCompose {
		add("lifecycle", "Compose lifecycle", "Compose orchestration is not managed by onboarding", "",
			`Config.Labels."com.docker.compose.project"`, unsupported)
	}

	if info.Config.Healthcheck != nil && len(info.Config.Healthcheck.Test) > 0 {
		addPreviewHealthcheck(info.Config.Healthcheck, isStateful, add)
	}
}

func addPreviewSidecarsAndResources(
	info container.InspectResponse, containers []container.Summary, isStateful bool, add previewAdder,
) {
	mapped := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED
	kept := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE
	unsupported := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED

	for _, other := range containers {
		if !isPreviewSharer(info, other) {
			continue
		}

		name := other.ID
		if len(other.Names) > 0 {
			name = strings.TrimPrefix(other.Names[0], "/")
		}

		status := kept
		if isStateful {
			status = unsupported
		}

		add("sidecars", "Network sidecar", name, "", "", status)
	}

	limits := info.HostConfig.Resources
	if limits.NanoCPUs != 0 || limits.Memory != 0 || limits.MemorySwap != 0 {
		status, path := mapped, "app.resources"
		if isStateful {
			status, path = unsupported, ""
		}

		summary := fmt.Sprintf("cpu=%g, memory=%d, swap=%d",
			float64(limits.NanoCPUs)/float64(time.Second), limits.Memory, limits.MemorySwap)
		add("resources", "Resources", summary, path, "HostConfig.Resources", status)
	}

	if limits.CPUQuota != 0 || limits.CPUPeriod != 0 || limits.CPUShares != 0 ||
		limits.CpusetCpus != "" || limits.CpusetMems != "" {
		status := kept
		if isStateful {
			status = unsupported
		}

		summary := fmt.Sprintf("quota=%d, period=%d, shares=%d, cpus=%s, mems=%s",
			limits.CPUQuota, limits.CPUPeriod, limits.CPUShares, limits.CpusetCpus, limits.CpusetMems)
		add("resources", "CPU scheduling", summary, "", "HostConfig.Resources", status)
	}

	addPreviewOtherResources(limits, isStateful, add)
}

func isPreviewSharer(info container.InspectResponse, other container.Summary) bool {
	mode := other.HostConfig.NetworkMode
	if !strings.HasPrefix(mode, "container:") {
		return false
	}

	ref := strings.TrimPrefix(mode, "container:")

	return ref != "" && (ref == strings.TrimPrefix(info.Name, "/") || strings.HasPrefix(info.ID, ref))
}

func keys[M ~map[K]V, K ~string, V any](m M) []K {
	out := make([]K, 0, len(m))
	for key := range m {
		out = append(out, key)
	}

	slices.Sort(out)

	return out
}

func previewUnmappedStatus(isStateful bool) pb.OnboardPreviewStatus {
	if isStateful {
		return pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED
	}

	return pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE
}

func addPreviewMountOptions(point container.MountPoint, isStateful bool, add previewAdder) {
	if point.RW && point.Mode == "" && point.Propagation == "" && point.Driver == "" {
		return
	}

	summary := fmt.Sprintf("%s: writable=%t, mode=%s, propagation=%s, driver=%s",
		point.Destination, point.RW, point.Mode, point.Propagation, point.Driver)
	add("volumes", "Mount options", summary, "", "Mounts", previewUnmappedStatus(isStateful))
}

func addPreviewHealthcheck(hc *container.HealthConfig, isStateful bool, add previewAdder) {
	summary := fmt.Sprintf("%s; interval=%s, timeout=%s, retries=%d",
		strings.Join(hc.Test, " "), hc.Interval, hc.Timeout, hc.Retries)
	status, path := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED, "app.healthcheck"

	if hc.Test[0] != dockerHealthcheckShell {
		status, path = previewUnmappedStatus(isStateful), ""
	}

	add("healthcheck", "Healthcheck", summary, path, "Config.Healthcheck", status)

	if hc.StartPeriod != 0 || hc.StartInterval != 0 || hc.Interval%time.Second != 0 || hc.Timeout%time.Second != 0 {
		options := fmt.Sprintf("start period=%s, start interval=%s, test=%s, interval=%s, timeout=%s",
			hc.StartPeriod, hc.StartInterval, strings.Join(hc.Test, " "), hc.Interval, hc.Timeout)
		add("healthcheck", "Healthcheck options", options, "", "Config.Healthcheck", previewUnmappedStatus(isStateful))
	}
}

func addPreviewOtherResources(limits container.Resources, isStateful bool, add previewAdder) {
	value := reflect.ValueOf(limits)
	kind := value.Type()

	for i := range value.NumField() {
		name := kind.Field(i).Name
		switch name {
		case "NanoCPUs", "Memory", "MemorySwap", "CPUQuota", "CPUPeriod", "CPUShares", "CpusetCpus", "CpusetMems":
			continue
		}

		field := value.Field(i)
		if field.IsZero() || (field.Kind() == reflect.Slice && field.Len() == 0) {
			continue
		}

		raw, err := json.Marshal(field.Interface())
		if err != nil {
			continue
		}

		add("resources", name, string(raw), "", "HostConfig.Resources."+name, previewUnmappedStatus(isStateful))
	}
}
