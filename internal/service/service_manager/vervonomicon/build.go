package vervonomicon

import (
	"sort"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func BuildFromInspect(serviceName string, info container.InspectResponse) (map[string][]byte, error) {
	if info.Config == nil {
		return nil, rerrors.New("container inspect has no config")
	}

	index := verv.Index{Version: recognisedMajorVersion, Service: verv.Service{Name: serviceName}}
	app := verv.App{Image: info.Config.Image, Env: inspectEnvKeys(info.Config.Env)}

	if info.NetworkSettings != nil {
		app.Ports = inspectPublishedPorts(info.NetworkSettings.Ports)
	}

	deployment := verv.Deployment{App: app}

	indexYaml, err := yaml.Marshal(index)
	if err != nil {
		return nil, rerrors.Wrap(err, "error marshaling vervonomicon index")
	}

	deploymentYaml, err := yaml.Marshal(deployment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error marshaling vervonomicon deployment")
	}

	return map[string][]byte{indexFileName: indexYaml, defaultDeploymentFile: deploymentYaml}, nil
}

func inspectEnvKeys(env []string) map[string]string {
	keys := make(map[string]string, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if key != "" {
			keys[key] = ""
		}
	}

	return keys
}

func inspectPublishedPorts(bindings nat.PortMap) []verv.Port {
	var ports []verv.Port

	for port, hosts := range bindings {
		protocol := verv.Protocol(port.Proto())
		if protocol != verv.ProtocolTcp && protocol != verv.ProtocolUdp {
			continue
		}

		containerPort, err := strconv.Atoi(port.Port())
		if err != nil || containerPort < 1 || containerPort > 65535 {
			continue
		}

		for _, host := range hosts {
			hostPort, err := strconv.Atoi(host.HostPort)
			if err != nil || hostPort < 1 || hostPort > 65535 {
				continue
			}

			ports = append(ports, verv.Port{Port: containerPort, Protocol: protocol, ExposeTo: hostPort})
		}
	}

	sort.Slice(ports, func(i, j int) bool {
		if ports[i].Port != ports[j].Port {
			return ports[i].Port < ports[j].Port
		}

		if ports[i].Protocol != ports[j].Protocol {
			return ports[i].Protocol < ports[j].Protocol
		}

		return ports[i].ExposeTo < ports[j].ExposeTo
	})

	return ports
}
