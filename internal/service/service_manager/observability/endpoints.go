package observability

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	runningContainerState = "running"
	sidecarTrueValue      = "true"
	localhostIP           = "127.0.0.1"
)

type resolvedBackend struct {
	baseURL string
	network string
}

type linkEndpointSpec struct {
	defaultPort int
	markerLabel string
}

func linkSpec(kind string) linkEndpointSpec {
	switch kind {
	case domain.ObservabilityEngineGrafana:
		return linkEndpointSpec{defaultPort: domain.GrafanaDefaultPort, markerLabel: labels.GrafanaInstanceLabel}
	case domain.ObservabilityEngineLoki:
		return linkEndpointSpec{defaultPort: domain.LokiDefaultPort, markerLabel: labels.LokiInstanceLabel}
	case domain.ObservabilityEngineVictoriaMetrics:
		return linkEndpointSpec{
			defaultPort: domain.VictoriaMetricsDefaultPort, markerLabel: labels.VictoriaMetricsInstanceLabel,
		}
	case domain.ObservabilityEngineTempo:
		return linkEndpointSpec{defaultPort: domain.TempoDefaultPort, markerLabel: labels.TempoInstanceLabel}
	default:
		return linkEndpointSpec{defaultPort: 0}
	}
}

func (p *Plugin) dockerAPI() (client.APIClient, error) {
	if p.deps.Docker != nil && p.deps.Docker.Client() != nil {
		return p.deps.Docker.Client(), nil
	}

	if p.deps.NodeClients != nil && p.deps.NodeClients.Docker() != nil {
		return p.deps.NodeClients.Docker().Client(), nil
	}

	return nil, rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, "docker client is not configured")
}

func (p *Plugin) daemonHost() string {
	if p.deps.Docker == nil {
		return ""
	}

	return p.deps.Docker.Host()
}

func listContainersByLabel(
	ctx context.Context, api client.APIClient, labelKey, labelValue string, onlyRunning bool,
) ([]container.Summary, error) {
	filterArgs := filters.NewArgs(filters.Arg("label", labelKey))
	if labelValue != "" {
		filterArgs = filters.NewArgs(filters.Arg("label", labelKey+"="+labelValue))
	}

	list, err := api.ContainerList(ctx, container.ListOptions{All: !onlyRunning, Filters: filterArgs})
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers by label "+labelKey)
	}

	out := make([]container.Summary, 0, len(list))

	for _, item := range list {
		if labelValue != "" && item.Labels[labelKey] != labelValue {
			continue
		}

		if labelValue == "" && item.Labels[labelKey] == "" {
			continue
		}

		out = append(out, item)
	}

	return out, nil
}

func findServiceContainers(
	ctx context.Context, api client.APIClient, serviceName, markerLabel string, onlyRunning bool,
) ([]container.Summary, error) {
	list, err := listContainersByLabel(ctx, api, labels.VervServiceLabel, serviceName, onlyRunning)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	filtered := make([]container.Summary, 0, len(list))
	markerMatches := make([]container.Summary, 0, len(list))

	for _, item := range list {
		if item.Labels[labels.PostgresExporterLabel] != "" || item.Labels[labels.AlloyCollectorLabel] != "" {
			continue
		}

		if item.Labels[labels.Sidecar] == sidecarTrueValue {
			continue
		}

		filtered = append(filtered, item)

		if markerLabel != "" && item.Labels[markerLabel] != "" {
			markerMatches = append(markerMatches, item)
		}
	}

	chosen := filtered
	if len(markerMatches) > 0 {
		chosen = markerMatches
	}

	slices.SortFunc(chosen, func(a, b container.Summary) int {
		return strings.Compare(a.ID, b.ID)
	})

	return chosen, nil
}

func inspectContainer(ctx context.Context, api client.APIClient, id string) (container.InspectResponse, error) {
	info, err := api.ContainerInspect(ctx, id)
	if err != nil {
		return container.InspectResponse{}, rerrors.Wrap(err, "error inspecting container")
	}

	return info, nil
}

func resolveLinkBackend(
	ctx context.Context, api client.APIClient, link domain.ObservabilityToolLink, kind string,
) (resolvedBackend, error) {
	spec := linkSpec(kind)

	if link.Source == domain.ToolLinkSourceExternal {
		base := strings.TrimRight(strings.TrimSpace(link.ExternalURL), "/")
		if base == "" {
			return resolvedBackend{}, rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, kind+" external URL is empty")
		}

		return resolvedBackend{baseURL: base}, nil
	}

	infos, err := resolveInstanceContainers(ctx, api, link.ServiceName, spec.markerLabel)
	if err != nil {
		return resolvedBackend{}, rerrors.Wrap(err)
	}

	info := infos[0]
	port := containerPortFor(info, spec.defaultPort)
	ip, network := containerIPAndNetwork(info, []string{env.VervNetwork})

	if ip == "" {
		return resolvedBackend{}, rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, kind+" instance has no IP address")
	}

	hostPort := net.JoinHostPort(ip, strconv.Itoa(port))

	return resolvedBackend{
		baseURL: httpSchemePrefix + hostPort,
		network: network,
	}, nil
}

func resolveInstanceContainers(
	ctx context.Context, api client.APIClient, serviceName, markerLabel string,
) ([]container.InspectResponse, error) {
	list, err := findServiceContainers(ctx, api, serviceName, markerLabel, false)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if len(list) == 0 {
		return nil, rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, "service "+serviceName+" has no containers")
	}

	ordered := orderRunningFirst(list)
	infos := make([]container.InspectResponse, 0, len(ordered))

	for _, item := range ordered {
		info, err := inspectContainer(ctx, api, item.ID)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		infos = append(infos, info)
	}

	return infos, nil
}

func orderRunningFirst(list []container.Summary) []container.Summary {
	ordered := slices.Clone(list)
	slices.SortFunc(ordered, func(a, b container.Summary) int {
		aRunning := a.State == runningContainerState
		bRunning := b.State == runningContainerState

		if aRunning != bRunning {
			if aRunning {
				return -1
			}

			return 1
		}

		return strings.Compare(a.ID, b.ID)
	})

	return ordered
}

func containerPortFor(info container.InspectResponse, defaultPort int) int {
	if defaultPort > 0 && hasContainerPort(info, defaultPort) {
		return defaultPort
	}

	if info.Config != nil {
		labelPort, convErr := strconv.Atoi(info.Config.Labels[labels.PortLabel])
		if convErr == nil && labelPort > 0 {
			return labelPort
		}
	}

	if defaultPort > 0 {
		return defaultPort
	}

	ports := exposedPrivatePorts(info)
	if len(ports) > 0 {
		return ports[0]
	}

	return 0
}

func hasContainerPort(info container.InspectResponse, port int) bool {
	p := nat.Port(strconv.Itoa(port) + "/tcp")

	if info.Config != nil {
		if _, ok := info.Config.ExposedPorts[p]; ok {
			return true
		}
	}

	if info.NetworkSettings != nil {
		_, ok := info.NetworkSettings.Ports[p]

		return ok
	}

	return false
}

func exposedPrivatePorts(info container.InspectResponse) []int {
	seen := map[int]struct{}{}

	if info.Config != nil {
		for p := range info.Config.ExposedPorts {
			seen[p.Int()] = struct{}{}
		}
	}

	if info.NetworkSettings != nil {
		for p := range info.NetworkSettings.Ports {
			seen[p.Int()] = struct{}{}
		}
	}

	out := make([]int, 0, len(seen))
	for port := range seen {
		if port > 0 {
			out = append(out, port)
		}
	}

	slices.Sort(out)

	return out
}

func containerIPAndNetwork(info container.InspectResponse, preferredNetworks []string) (string, string) {
	if info.NetworkSettings == nil || len(info.NetworkSettings.Networks) == 0 {
		return "", ""
	}

	for _, name := range preferredNetworks {
		if ep := info.NetworkSettings.Networks[name]; ep != nil && ep.IPAddress != "" {
			return ep.IPAddress, name
		}
	}

	names := make([]string, 0, len(info.NetworkSettings.Networks))
	for name := range info.NetworkSettings.Networks {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		if ep := info.NetworkSettings.Networks[name]; ep != nil && ep.IPAddress != "" {
			return ep.IPAddress, name
		}
	}

	return "", ""
}

func (p *Plugin) resolveGrafanaBrowserURL(ctx context.Context, link domain.ObservabilityToolLink) (string, error) {
	if link.BrowserURL != "" {
		return strings.TrimRight(link.BrowserURL, "/"), nil
	}

	if link.Source == domain.ToolLinkSourceExternal {
		return strings.TrimRight(link.ExternalURL, "/"), nil
	}

	if link.Source != domain.ToolLinkSourceInstance {
		return "", nil
	}

	api, err := p.dockerAPI()
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	spec := linkSpec(domain.ObservabilityEngineGrafana)

	list, err := findServiceContainers(ctx, api, link.ServiceName, spec.markerLabel, true)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if len(list) == 0 {
		return "", nil
	}

	ordered := orderRunningFirst(list)

	info, err := inspectContainer(ctx, api, ordered[0].ID)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	port := containerPortFor(info, spec.defaultPort)
	hostPort := publishedHostPort(info, port)

	if hostPort == "" {
		return "", nil
	}

	host := daemonDialHost(p.daemonHost())

	return "http://" + net.JoinHostPort(host, hostPort), nil
}

func publishedHostPort(info container.InspectResponse, port int) string {
	if info.NetworkSettings == nil || port <= 0 {
		return ""
	}

	bindings := info.NetworkSettings.Ports[nat.Port(strconv.Itoa(port)+"/tcp")]
	for _, b := range bindings {
		if b.HostPort != "" {
			return b.HostPort
		}
	}

	return ""
}

func daemonDialHost(daemonHost string) string {
	u, err := url.Parse(daemonHost)
	if err == nil && (u.Scheme == "tcp" || u.Scheme == schemeHTTP || u.Scheme == schemeHTTPS) && u.Hostname() != "" {
		return u.Hostname()
	}

	return localhostIP
}

func (p *Plugin) resolveTempoOTLPTarget(
	ctx context.Context, link domain.ObservabilityToolLink,
) (string, string, error) {
	if link.Source == domain.ToolLinkSourceExternal {
		target, err := tempoOtlpTargetFromURL(link.ExternalURL)
		if err != nil {
			return "", "", rerrors.Wrap(err)
		}

		return target, "", nil
	}

	api, err := p.dockerAPI()
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	spec := linkSpec(domain.ObservabilityEngineTempo)

	list, err := findServiceContainers(ctx, api, link.ServiceName, spec.markerLabel, true)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	if len(list) == 0 {
		return "", "", rerrors.Wrap(
			user_errors.ErrObservabilityTargetNotFound, "tempo service "+link.ServiceName+" not found",
		)
	}

	ordered := orderRunningFirst(list)

	info, err := inspectContainer(ctx, api, ordered[0].ID)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	ip, network := containerIPAndNetwork(info, []string{env.VervNetwork})
	if ip == "" {
		return "", "", rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, "tempo container has no IP")
	}

	target := net.JoinHostPort(ip, strconv.Itoa(domain.TempoOtlpGrpcPort))

	return target, network, nil
}
