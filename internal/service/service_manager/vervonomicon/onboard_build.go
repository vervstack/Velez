package vervonomicon

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/distribution/reference"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

const (
	onboardTcpProtocol = "tcp"
)

var invalidOnboardVolumeName = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

type OnboardOptions struct {
	ServiceName    string
	Environment    string
	ImageName      string
	ImageTag       string
	IsKeepingPorts bool
	IsCluster      bool
	Ports          []*pb.Port
	BindMountLinks []*pb.RegisterContainer_Request_BindMountLink
}

func onboardImage(current, imageName, tag string) (string, error) {
	if imageName == "" && tag == "" {
		return current, nil
	}

	base := current
	if imageName != "" {
		base = imageName
	}

	named, err := reference.ParseNormalizedNamed(base)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if tag != "" {
		named, err = reference.WithTag(reference.TrimNamed(named), tag)
		if err != nil {
			return "", rerrors.Wrap(err)
		}
	}

	return reference.FamiliarString(named), nil
}

// OnboardFiles builds the same deployment for preview and registration.
func OnboardFiles(
	files map[string][]byte, serviceInfo, networkInfo container.InspectResponse, opts OnboardOptions,
) (map[string][]byte, error) {
	if serviceInfo.Config == nil {
		return nil, rerrors.New("container has no config")
	}

	config := *serviceInfo.Config
	info := serviceInfo

	info.Config = &config

	image, err := onboardImage(config.Image, opts.ImageName, opts.ImageTag)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	config.Image = image

	info.ContainerJSONBase = &container.ContainerJSONBase{}
	if serviceInfo.ContainerJSONBase != nil {
		*info.ContainerJSONBase = *serviceInfo.ContainerJSONBase
	}

	info.HostConfig = &container.HostConfig{}
	info.NetworkSettings = &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{}}

	if networkInfo.NetworkSettings != nil {
		info.NetworkSettings.Networks = networkInfo.NetworkSettings.Networks
		info.NetworkSettings.Ports = normalizeOnboardPorts(networkInfo.NetworkSettings.Ports)
	}

	if !opts.IsCluster && !opts.IsKeepingPorts {
		info.NetworkSettings.Ports = requestedOnboardPorts(opts.Ports)
	}

	generated, err := BuildFromInspect(opts.ServiceName, info)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	observed, err := MergeEnvironment(generated, "")
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	observed.Deployment.App.Volumes = OnboardVolumes(serviceInfo.Mounts, opts)
	observed.Deployment.App.Command = strings.Join(serviceInfo.Config.Cmd, " ")

	if len(files) == 0 {
		files = generated
	}

	return MergeOnboardDeployment(files, opts.Environment, observed)
}

func normalizeOnboardPorts(ports nat.PortMap) nat.PortMap {
	result := make(nat.PortMap)

	for port, bindings := range ports {
		if len(bindings) == 0 {
			continue
		}

		result[port] = []nat.PortBinding{{HostPort: bindings[0].HostPort}}
	}

	return result
}

func requestedOnboardPorts(ports []*pb.Port) nat.PortMap {
	result := make(nat.PortMap)

	for _, port := range ports {
		protocol := strings.ToLower(port.GetProtocol().String())
		if protocol != onboardTcpProtocol && protocol != "udp" {
			continue
		}

		if port.GetExposedTo() == 0 {
			continue
		}

		key, err := nat.NewPort(protocol, strconv.FormatUint(uint64(port.GetServicePortNumber()), 10))
		if err != nil {
			continue
		}

		result[key] = []nat.PortBinding{{HostPort: strconv.FormatUint(uint64(port.GetExposedTo()), 10)}}
	}

	return result
}

func OnboardVolumes(points []container.MountPoint, opts OnboardOptions) []verv.VolumeMount {
	result := make([]verv.VolumeMount, 0, len(points))
	for _, point := range points {
		name := point.Name
		if point.Type == mount.TypeBind {
			name = ""

			for _, link := range opts.BindMountLinks {
				if link.GetSource() != point.Source || link.GetIsKeptAsBind() {
					continue
				}

				name = link.GetVolumeName()
				if name == "" {
					name = invalidOnboardVolumeName.ReplaceAllString(opts.ServiceName+"_"+strings.Trim(point.Destination, "/"), "_")
				}
			}
		}

		if name != "" {
			result = append(result, verv.VolumeMount{Name: name, Path: point.Destination, IsReadOnly: !point.RW})
		}
	}

	return result
}
