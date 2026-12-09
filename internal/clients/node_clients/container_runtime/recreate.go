package container_runtime

import (
	"context"
	"maps"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"
)

// RecreateSpec holds the preserved configuration used to create a replacement.
type RecreateSpec struct {
	Config     container.Config
	HostConfig container.HostConfig
	Networking *network.NetworkingConfig
}

// PrepareRecreate copies the source configuration and applies transforms before and after mount preservation.
func PrepareRecreate(
	source container.InspectResponse, transform func(*container.Config, *container.HostConfig),
	transformMounts func(*container.HostConfig),
) RecreateSpec {
	config := *source.Config
	hostConfig := *source.HostConfig

	if transform != nil {
		transform(&config, &hostConfig)
	}

	if hostConfig.NetworkMode.IsContainer() {
		config.Hostname = ""
		config.Domainname = ""
		config.ExposedPorts = nil
		hostConfig.PortBindings = nil
		hostConfig.PublishAllPorts = false
	}

	preserveResolvedMounts(&hostConfig, source.Mounts)

	if transformMounts != nil {
		transformMounts(&hostConfig)
	}

	var endpoints *network.NetworkingConfig

	if !hostConfig.NetworkMode.IsContainer() {
		endpoints = replacementEndpoints(source)
	}

	if source.State != nil && source.State.Running &&
		!hostConfig.NetworkMode.IsContainer() && source.NetworkSettings != nil {
		hostConfig.PortBindings = maps.Clone(hostConfig.PortBindings)
		if hostConfig.PortBindings == nil {
			hostConfig.PortBindings = make(nat.PortMap)
		}

		for port, bindings := range source.NetworkSettings.Ports {
			if len(bindings) > 0 {
				hostConfig.PortBindings[port] = bindings
			}
		}
	}

	return RecreateSpec{Config: config, HostConfig: hostConfig, Networking: endpoints}
}

// Create creates the replacement without starting it or managing rollback.
// It calls the Docker API directly, so no environment labels are stamped here
// (unlike dockerRuntime.ContainerCreate) - the caller must stamp Config.Labels
// beforehand; PrepareRecreate only copies the source's labels verbatim.
func (s *RecreateSpec) Create(
	ctx context.Context, cli client.APIClient, name string,
) (container.CreateResponse, error) {
	created, err := cli.ContainerCreate(ctx, &s.Config, &s.HostConfig, s.Networking, nil, name)
	if err != nil {
		return created, rerrors.Wrap(err)
	}

	return created, nil
}
