package vervonomicon

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	"go.vervstack.ru/Velez/internal/domain/labels"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func MatreshkaConfigName(serviceName, image string, imageLabels map[string]string) string {
	prefix := ""
	if imageLabels[labels.MatreshkaConfigLabel] == strconv.FormatBool(true) {
		prefix = "verv"
	} else if strings.Contains(image, "postgres") {
		prefix = "pg"
	}

	if prefix != "" && !strings.HasPrefix(serviceName, prefix) {
		return prefix + "_" + serviceName
	}

	return serviceName
}

const (
	defaultBridgeNetworkName = "bridge"
	hostNetworkName          = "host"
	noneNetworkName          = "none"
)

var errUnrepresentablePortBinding = rerrors.New(
	"published port binding cannot be represented without losing host address or duplicate bindings",
)

func BuildFromInspect(
	serviceName string, info container.InspectResponse, variables ...map[string]string,
) (map[string][]byte, error) {
	if info.Config == nil {
		return nil, rerrors.New("container inspect has no config")
	}

	index := verv.Index{Version: recognisedMajorVersion, Service: verv.Service{Name: serviceName}}
	app := verv.App{Image: info.Config.Image, Env: inspectEnvKeys(info.Config.Env)}

	published, err := PublishedPortsFromInspect(info)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if info.NetworkSettings != nil {
		app.Ports = inspectPublishedPorts(info.NetworkSettings.Ports)
	}

	var knownVariables map[string]string

	if len(variables) > 0 {
		knownVariables = variables[0]
	}

	env := EnvFromInspect(info.Config.Env, knownVariables)
	dependencies := DependenciesFromLabel(info.Config.Labels[labels.DependsOnLabel])
	deployment := verv.Deployment{
		App: app, Networks: NetworksFromInspect(info), Env: &env, Published: &published, Dependencies: dependencies,
	}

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

func PublishedPortsFromInspect(info container.InspectResponse) ([]verv.PublishedPort, error) {
	err := validateConfiguredPortBindings(info)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	published := make([]verv.PublishedPort, 0)
	if info.NetworkSettings == nil {
		return published, nil
	}

	for _, bindings := range info.NetworkSettings.Ports {
		for _, binding := range bindings {
			if binding.HostIP != "" && binding.HostIP != placeholderHostAllZeros {
				return nil, rerrors.Wrap(errUnrepresentablePortBinding)
			}
		}
	}

	ports := inspectPublishedPorts(info.NetworkSettings.Ports)
	seen := make(map[string]int)

	for _, port := range ports {
		key := strconv.Itoa(port.Port) + "/" + string(port.Protocol)
		if host, ok := seen[key]; ok && host != port.ExposeTo {
			return nil, rerrors.Wrap(errUnrepresentablePortBinding)
		}

		seen[key] = port.ExposeTo

		entry := verv.PublishedPort{Host: port.ExposeTo, Container: port.Port, Proto: port.Protocol}

		if !slices.Contains(published, entry) {
			published = append(published, entry)
		}
	}

	return published, nil
}

func validateConfiguredPortBindings(info container.InspectResponse) error {
	if info.ContainerJSONBase != nil && info.HostConfig != nil {
		for port, bindings := range info.HostConfig.PortBindings {
			if port.Proto() != onboardTcpProtocol && port.Proto() != "udp" {
				return rerrors.Wrap(errUnrepresentablePortBinding)
			}

			if len(bindings) > 1 {
				return rerrors.Wrap(errUnrepresentablePortBinding)
			}

			for _, binding := range bindings {
				if binding.HostIP != "" && binding.HostIP != placeholderHostAllZeros {
					return rerrors.Wrap(errUnrepresentablePortBinding)
				}
			}
		}
	}

	return nil
}

func EnvFromInspect(env []string, variables map[string]string) map[string]verv.EnvEntry {
	result := make(map[string]verv.EnvEntry, len(env))
	for _, pair := range env {
		key, value, isSet := strings.Cut(pair, "=")
		if key == "" || !isSet {
			continue
		}

		if _, ok := variables[key]; ok {
			name := key

			result[key] = verv.EnvEntry{VervVariable: &name}
		} else {
			result[key] = verv.EnvEntry{Value: &value}
		}
	}

	return result
}

// NetworksFromInspect captures the container's user-defined docker networks
// and their requested aliases as type=docker vervonomicon entries. The
// default bridge/host/none attachments are never captured. VCN (tailscale)
// attachments are not derivable from a single container's inspect data and
// are never generated.
func NetworksFromInspect(info container.InspectResponse) []verv.Network {
	if info.NetworkSettings == nil {
		return nil
	}

	ownName, ownId := "", ""
	if info.ContainerJSONBase != nil {
		ownName = strings.TrimPrefix(info.Name, "/")
		ownId = info.ID
	}

	networks := make([]verv.Network, 0, len(info.NetworkSettings.Networks))

	for name, endpoint := range info.NetworkSettings.Networks {
		if !isUserDefinedDockerNetwork(name) {
			continue
		}

		entry := verv.Network{Type: verv.NetworkTypeDocker, Name: name}

		if endpoint != nil {
			for _, alias := range endpoint.Aliases {
				isOwnAlias := alias == ownName || (alias != "" && strings.HasPrefix(ownId, alias))
				if !isOwnAlias {
					entry.Aliases = append(entry.Aliases, alias)
				}
			}

			sort.Strings(entry.Aliases)
		}

		networks = append(networks, entry)
	}

	sort.Slice(networks, func(i, j int) bool { return networks[i].Name < networks[j].Name })

	return networks
}

func isUserDefinedDockerNetwork(name string) bool {
	return !IsEphemeralOnboardNetwork(name)
}

func IsEphemeralOnboardNetwork(name string) bool {
	return name == defaultBridgeNetworkName || name == hostNetworkName || name == noneNetworkName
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

func DependenciesFromLabel(value string) []string {
	result := make([]string, 0)

	for name := range strings.SplitSeq(value, ",") {
		name = strings.TrimSpace(name)
		if name != "" && !slices.Contains(result, name) {
			result = append(result, name)
		}
	}

	sort.Strings(result)

	return result
}
