package vervonomicon

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/go-connections/nat"
	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/register_preview"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

const (
	onboardMapped      = pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_MAPPED
	onboardUnsupported = pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_UNSUPPORTED
	onboardEphemeral   = pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_EPHEMERAL
	onboardKept        = pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_KEPT_NOT_DECLARABLE

	runtimeKeptHint = "Supported by default container runtime"
)

type onboardBlocks struct{ items []*pb.OnboardPreviewBlock }

func (b *onboardBlocks) add(kind, title, summary, fieldPath, jsonPath string, status pb.OnboardPreviewStatus) {
	block := &pb.OnboardPreviewBlock{Kind: kind, Title: title, Summary: summary, FieldPath: fieldPath,
		ContainerJsonPath: jsonPath, Status: status}

	b.items = append(b.items, block)
}

func OnboardDiffBlocks(
	service, network container.InspectResponse, opts OnboardOptions, descriptor verv.Descriptor,
) []*pb.OnboardPreviewBlock {
	blocks := &onboardBlocks{}
	blocks.addConfig(service, descriptor)
	blocks.addHostSettings(service)
	blocks.addNetworks(network)
	blocks.addPorts(network, descriptor)
	blocks.addMounts(service, opts)

	for _, block := range blocks.items {
		if block.GetStatus() == onboardKept && block.GetHint() == "" {
			block.Hint = runtimeKeptHint
		}
	}

	return blocks.items
}

func (b *onboardBlocks) addConfig(service container.InspectResponse, descriptor verv.Descriptor) {
	if service.Config == nil {
		return
	}

	b.add("image", "Image", service.Config.Image, "app.image", "Config.Image", onboardMapped)

	for _, pair := range service.Config.Env {
		key, value, _ := strings.Cut(pair, "=")
		if register_preview.IsSecretName(key) || isSensitiveEnv(key, descriptor.Index.Config.Sensitive) {
			value = "***"
		}

		b.add("env", "Environment", key+"="+value, "env", "Config.Env", onboardMapped)
	}

	if len(service.Config.Entrypoint) > 0 {
		b.add("entrypoint", "Entrypoint", strings.Join(service.Config.Entrypoint, " "), "",
			"Config.Entrypoint", onboardKept)
	}

	if len(service.Config.Cmd) > 0 {
		b.add("command", "Command", strings.Join(service.Config.Cmd, " "), "app.command", "Config.Cmd", onboardMapped)
	}
}

func (b *onboardBlocks) addNetworks(info container.InspectResponse) {
	if info.NetworkSettings == nil {
		return
	}

	names := make([]string, 0, len(info.NetworkSettings.Networks))
	for name := range info.NetworkSettings.Networks {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		status := onboardMapped
		if IsEphemeralOnboardNetwork(name) {
			status = onboardEphemeral
		}

		b.add("networks", "Network", name, "networks", fmt.Sprintf("NetworkSettings.Networks.%q", name), status)
	}
}

func (b *onboardBlocks) addPorts(info container.InspectResponse, descriptor verv.Descriptor) {
	if info.NetworkSettings == nil {
		return
	}

	ports := make([]nat.Port, 0, len(info.NetworkSettings.Ports))
	for port := range info.NetworkSettings.Ports {
		ports = append(ports, port)
	}

	slices.Sort(ports)

	for _, port := range ports {
		status := pb.OnboardPreviewStatus_ONBOARD_PREVIEW_STATUS_NOT_EXPORTED

		if descriptor.Deployment.Published != nil {
			for _, target := range *descriptor.Deployment.Published {
				if strconv.Itoa(target.Container) == port.Port() && string(target.Proto) == port.Proto() {
					status = onboardMapped
				}
			}
		}

		for _, binding := range info.NetworkSettings.Ports[port] {
			b.add("ports", "Published port", binding.HostPort+" -> "+string(port), "published",
				fmt.Sprintf("HostConfig.PortBindings.%q", port), status)
		}
	}
}

func (b *onboardBlocks) addMounts(info container.InspectResponse, opts OnboardOptions) {
	volumes := OnboardVolumes(info.Mounts, opts)
	for _, point := range info.Mounts {
		name, status := point.Name, onboardMapped
		if point.Type == mount.TypeBind {
			name, status = point.Source, onboardKept

			for _, link := range opts.BindMountLinks {
				if link.GetContainerId() != "" && link.GetContainerId() != info.ID {
					continue
				}

				if link.GetSource() == point.Source && !link.GetIsKeptAsBind() {
					status = onboardMapped
				}
			}
		}

		if point.Type != mount.TypeBind && point.Type != mount.TypeVolume {
			status = onboardUnsupported
		}

		b.add("volumes", "Mount", name+":"+point.Destination, "app.volumes", "Mounts", status)

		for _, volume := range volumes {
			if volume.Path == point.Destination {
				b.items[len(b.items)-1].TargetSummary = volume.Name + ":" + volume.Path
			}
		}
	}
}

func isSensitiveEnv(key string, sensitive []string) bool {
	for _, path := range sensitive {
		segments := strings.Split(path, ".")
		if path == key || segments[len(segments)-1] == key {
			return true
		}
	}

	return false
}

func (b *onboardBlocks) addHostSettings(info container.InspectResponse) {
	if info.HostConfig == nil {
		return
	}

	host := info.HostConfig
	if strings.HasPrefix(string(host.NetworkMode), "container:") {
		b.add("network", "Shared network namespace", string(host.NetworkMode), "", "HostConfig.NetworkMode",
			onboardUnsupported)
	}

	if host.Privileged {
		b.add("security", "Privileged", "true", "", "HostConfig.Privileged", onboardKept)
	}

	if host.ReadonlyRootfs {
		b.add("security", "Read-only root", "true", "", "HostConfig.ReadonlyRootfs", onboardKept)
	}

	if len(host.CapAdd) > 0 {
		b.add("security", "Added capabilities", strings.Join(host.CapAdd, ", "), "", "HostConfig.CapAdd", onboardKept)
	}

	if len(host.CapDrop) > 0 {
		b.add("security", "Dropped capabilities", strings.Join(host.CapDrop, ", "), "",
			"HostConfig.CapDrop", onboardKept)
	}

	if len(host.Devices) > 0 {
		b.add("devices", "Devices", fmt.Sprint(host.Devices), "", "HostConfig.Devices", onboardKept)
	}

	if len(host.DeviceRequests) > 0 {
		b.add("devices", "Device requests", fmt.Sprint(host.DeviceRequests), "",
			"HostConfig.DeviceRequests", onboardKept)
	}

	if len(host.SecurityOpt) > 0 {
		b.add("security", "Security options", strings.Join(host.SecurityOpt, ", "), "",
			"HostConfig.SecurityOpt", onboardKept)
	}

	if len(host.DNS) > 0 {
		b.add("network", "DNS servers", strings.Join(host.DNS, ", "), "", "HostConfig.Dns", onboardKept)
	}

	if len(host.ExtraHosts) > 0 {
		b.add("network", "Extra hosts", strings.Join(host.ExtraHosts, ", "), "", "HostConfig.ExtraHosts", onboardKept)
	}

	if len(host.Sysctls) > 0 {
		b.add("security", "Sysctls", fmt.Sprint(host.Sysctls), "", "HostConfig.Sysctls", onboardKept)
	}

	if info.Config != nil && info.Config.User != "" {
		b.add("user", "User", info.Config.User, "", "Config.User", onboardKept)
	}

	if info.Config != nil && info.Config.WorkingDir != "" {
		b.add("workingdir", "Working directory", info.Config.WorkingDir, "", "Config.WorkingDir", onboardKept)
	}

	b.addDroppedHostFields(reflect.ValueOf(*host), "HostConfig")
}

// Fields represented by other blocks, or displayed above with a descriptive title.
var onboardReportedHostFields = map[string]bool{
	"HostConfig.Binds": true, "HostConfig.Mounts": true, "HostConfig.PortBindings": true,
	"HostConfig.NetworkMode": true, "HostConfig.Privileged": true, "HostConfig.ReadonlyRootfs": true,
	"HostConfig.CapAdd": true, "HostConfig.CapDrop": true, "HostConfig.Devices": true,
	"HostConfig.DeviceRequests": true, "HostConfig.SecurityOpt": true, "HostConfig.DNS": true,
	"HostConfig.ExtraHosts": true, "HostConfig.Sysctls": true,
}

func (b *onboardBlocks) addDroppedHostFields(value reflect.Value, prefix string) {
	typ := value.Type()
	for i := range value.NumField() {
		field := value.Field(i)
		name := typ.Field(i).Name

		if name == "Resources" {
			b.addDroppedHostFields(field, prefix)

			continue
		}

		path := prefix + "." + name
		isExplicitEmptyPaths := (name == "MaskedPaths" || name == "ReadonlyPaths") && !field.IsNil()

		if onboardReportedHostFields[path] || (isEmptyHostField(field) && !isExplicitEmptyPaths) {
			continue
		}

		b.add("host", name, "Configured", "", path, onboardKept)
	}
}

func isEmptyHostField(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Map, reflect.Slice:
		return value.Len() == 0
	case reflect.Pointer:
		return value.IsNil()
	default:
		return value.IsZero()
	}
}
