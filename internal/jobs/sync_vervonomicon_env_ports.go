package jobs

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

var (
	errInvalidEnvEntry      = rerrors.New("env entry must contain exactly one of value or verv_variable")
	errVervVariableMissing  = rerrors.New("verv_variable not found in matreshka config")
	errInvalidPublishedPort = rerrors.New("published port is invalid or has duplicate container bindings")
)

func planEnvSync(
	desired map[string]verv.EnvEntry, actual []string, variables map[string]string,
) (map[string]string, bool, error) {
	resolved := make(map[string]string, len(desired))
	for name, entry := range desired {
		if (entry.Value == nil) == (entry.VervVariable == nil) {
			return nil, false, rerrors.Wrapf(errInvalidEnvEntry, "env %q", name)
		}

		if entry.Value != nil {
			resolved[name] = *entry.Value

			continue
		}

		value, found := variables[*entry.VervVariable]
		if !found {
			return nil, false, rerrors.Wrapf(errVervVariableMissing, "env %q references %q", name, *entry.VervVariable)
		}

		resolved[name] = value
	}

	live := make(map[string]string, len(actual))
	for _, pair := range actual {
		name, value, isSet := strings.Cut(pair, "=")
		if name != "" && isSet {
			live[name] = value
		}
	}

	return resolved, !maps.Equal(resolved, live), nil
}

func publishedPortsToApi(ports []verv.PublishedPort) ([]*velez_api.Port, error) {
	result := make([]*velez_api.Port, 0, len(ports))
	seen := make(map[string]struct{}, len(ports))

	for _, entry := range ports {
		if entry.Host < 1 || entry.Host > 65535 || entry.Container < 1 || entry.Container > 65535 ||
			(entry.Proto != verv.ProtocolTcp && entry.Proto != verv.ProtocolUdp) {
			return nil, rerrors.Wrap(errInvalidPublishedPort)
		}

		key := fmt.Sprintf("%d/%s", entry.Container, entry.Proto)
		if _, ok := seen[key]; ok {
			return nil, rerrors.Wrap(errInvalidPublishedPort)
		}

		seen[key] = struct{}{}

		protocol := velez_api.Port_tcp

		if entry.Proto == verv.ProtocolUdp {
			protocol = velez_api.Port_udp
		}

		host := uint32(entry.Host)
		port := &velez_api.Port{ServicePortNumber: uint32(entry.Container), Protocol: protocol, ExposedTo: &host}

		result = append(result, port)
	}

	return result, nil
}

func publishedPortsFromApi(ports []*velez_api.Port) ([]verv.PublishedPort, error) {
	result := make([]verv.PublishedPort, 0, len(ports))
	for _, port := range ports {
		if port == nil || port.ExposedTo == nil {
			return nil, rerrors.Wrap(errInvalidPublishedPort)
		}

		protocol := verv.ProtocolTcp

		switch port.GetProtocol() {
		case velez_api.Port_tcp, velez_api.Port_unknown:
		case velez_api.Port_udp:
			protocol = verv.ProtocolUdp
		default:
			return nil, rerrors.Wrap(errInvalidPublishedPort)
		}

		entry := verv.PublishedPort{
			Host: int(port.GetExposedTo()), Container: int(port.GetServicePortNumber()), Proto: protocol,
		}

		result = append(result, entry)
	}

	_, err := publishedPortsToApi(result)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return result, nil
}

func planPortsSync(desired, actual []verv.PublishedPort) bool {
	left := slices.Clone(desired)
	right := slices.Clone(actual)

	slices.SortFunc(left, comparePublishedPorts)
	slices.SortFunc(right, comparePublishedPorts)

	return !slices.Equal(left, right)
}

func comparePublishedPorts(a, b verv.PublishedPort) int {
	if a.Container != b.Container {
		if a.Container < b.Container {
			return -1
		}

		return 1
	}

	if a.Host != b.Host {
		if a.Host < b.Host {
			return -1
		}

		return 1
	}

	return strings.Compare(string(a.Proto), string(b.Proto))
}
