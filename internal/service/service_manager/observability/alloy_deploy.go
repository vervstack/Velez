package observability

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon"
	"go.vervstack.ru/Velez/internal/service/service_manager/vervonomicon/builtin"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	alloyReadyTimeout     = 45 * time.Second
	alloyPollInterval     = 500 * time.Millisecond
	alloyHTTPReqTimeout   = 15 * time.Second
	alloyHealthReqTimeout = 5 * time.Second
	configFilePerm        = 0o644
	otlpGRPCPort          = domain.AlloyOtlpGrpcPort
	otlpHTTPPort          = domain.AlloyOtlpHttpPort
	bridgeNetworkName     = "bridge"
	alloyBuiltinName      = "alloy"
	maxReloadErrBodyBytes = 4096
	maxHealthBodyBytes    = 1024
)

// ApplyAlloy reconciles Velez-managed Alloy (and cAdvisor/exporters) on target nodes and reloads config.
func (p *Plugin) ApplyAlloy(ctx context.Context, force bool) error {
	store, err := p.obsStorage()
	if err != nil {
		return rerrors.Wrap(err)
	}

	cfg, err := store.GetConfig(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error reading observability config for Alloy")
	}

	overrides, err := store.ListServiceOverrides(ctx)
	if err != nil {
		return rerrors.Wrap(err, "error listing service overrides for Alloy")
	}

	api, err := p.dockerAPI()
	if err != nil {
		return rerrors.Wrap(err)
	}

	localErr := p.applyAlloyLocal(ctx, api, cfg, overrides, force)

	var remoteErr error

	if p.deps.IsCluster != nil && p.deps.IsCluster() {
		remoteErr = p.applyAlloyRemoteNodes(ctx, cfg, overrides)
	}

	if localErr != nil && remoteErr != nil {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, localErr.Error()+"; "+remoteErr.Error())
	}

	if localErr != nil {
		return rerrors.Wrap(localErr)
	}

	if remoteErr != nil {
		return rerrors.Wrap(remoteErr)
	}

	return nil
}

func (p *Plugin) applyAlloyLocal(
	ctx context.Context, api client.APIClient, cfg domain.ObservabilityConfig,
	overrides domain.ServiceObservabilityOverrides, force bool,
) error {
	err := dockerutils.CreateNetwork(ctx, api, env.VervNetwork)
	if err != nil {
		return rerrors.Wrap(err, "error ensuring verv network")
	}

	renderIn, networks := p.resolveAlloyLinks(ctx, api, cfg)

	networks = dedupeStrings(networks)
	renderIn.ExtraMetricsTargets = p.extraMetricsTargets(ctx, api, overrides, networks)

	var pgErr error

	if isLinkLinked(cfg.MetricsLink) {
		pgErr = p.reconcilePgExporters(ctx, api, cfg, overrides)
		networks = appendExporterNetworks(ctx, api, networks)
	}

	networks = appendMetricsLabelNetworks(ctx, api, networks)
	networks = dedupeStrings(networks)

	if renderIn.VictoriaMetricsURL != "" {
		cadTarget, cadNet, err := ensureCadvisor(ctx, api)
		if err != nil {
			return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "cAdvisor ensure failed: "+err.Error())
		}

		renderIn.CadvisorTarget = cadTarget
		networks = appendIfPresent(networks, cadNet)
		networks = dedupeStrings(networks)
	} else {
		removeManagedCadvisor(ctx, api)
	}

	renderIn.ScrapeInterval = p.deps.ScrapeInterval

	desired := RenderAlloyConfig(renderIn)
	applyErr := p.applyAlloyToDaemon(ctx, api, desired, force, networks)

	if applyErr != nil && pgErr != nil {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, applyErr.Error()+"; "+pgErr.Error())
	}

	if applyErr != nil {
		return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, applyErr.Error())
	}

	if pgErr != nil {
		return rerrors.Wrap(pgErr)
	}

	return nil
}

func (p *Plugin) resolveAlloyLinks(
	ctx context.Context, api client.APIClient, cfg domain.ObservabilityConfig,
) (AlloyRenderInput, []string) {
	networks := []string{env.VervNetwork, bridgeNetworkName}
	renderIn := AlloyRenderInput{Config: cfg}

	if isLinkLinked(cfg.LogsLink) {
		backend, err := resolveLinkBackend(ctx, api, cfg.LogsLink, domain.ObservabilityEngineLoki)
		if err != nil {
			log.Ctx(ctx).Warn().Err(err).Msg("Alloy logs backend link unresolved; omitting loki pipeline")
		} else {
			renderIn.LokiPushURL = backend.baseURL
			networks = appendIfPresent(networks, backend.network)
		}
	}

	if isLinkLinked(cfg.MetricsLink) {
		backend, err := resolveLinkBackend(ctx, api, cfg.MetricsLink, domain.ObservabilityEngineVictoriaMetrics)
		if err != nil {
			log.Ctx(ctx).Warn().Err(err).Msg("Alloy metrics backend link unresolved; omitting metrics pipeline")
		} else {
			renderIn.VictoriaMetricsURL = backend.baseURL
			networks = appendIfPresent(networks, backend.network)
		}
	}

	if isLinkLinked(cfg.TracesLink) {
		target, netName, err := p.resolveTempoOTLPTarget(ctx, cfg.TracesLink)
		if err != nil {
			log.Ctx(ctx).Warn().Err(err).Msg("Alloy traces backend link unresolved; omitting otlp pipeline")
		} else {
			renderIn.TempoOTLPEndpoint = target
			networks = appendIfPresent(networks, netName)
		}
	}

	return renderIn, networks
}

func appendExporterNetworks(ctx context.Context, api client.APIClient, networks []string) []string {
	exporters, exErr := findExportersForPG(ctx, api, "")
	if exErr != nil {
		return networks
	}

	for _, ex := range exporters {
		exInfo, insErr := api.ContainerInspect(ctx, ex.ID)
		if insErr == nil {
			networks = append(networks, orderedNetworkNames(exInfo)...)
		}
	}

	return networks
}

func appendMetricsLabelNetworks(ctx context.Context, api client.APIClient, networks []string) []string {
	list, err := listContainersByLabel(ctx, api, labels.MetricsPortLabel, "", false)
	if err != nil {
		return networks
	}

	for _, item := range list {
		if item.Labels[labels.MetricsPortLabel] == "" || item.NetworkSettings == nil {
			continue
		}

		for netName := range item.NetworkSettings.Networks {
			networks = appendIfPresent(networks, netName)
		}
	}

	return networks
}

func (p *Plugin) extraMetricsTargets(
	ctx context.Context, api client.APIClient, overrides domain.ServiceObservabilityOverrides, networks []string,
) []AlloyScrapeTarget {
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	out := make([]AlloyScrapeTarget, 0, len(keys))

	for _, key := range keys {
		ov := overrides[key]
		if ov.MetricsPortEnabled == nil || !*ov.MetricsPortEnabled || ov.MetricsPort == 0 {
			continue
		}

		t, ok := extraTargetForOverride(ctx, api, key, ov, networks)
		if ok {
			out = append(out, t)
		}
	}

	return out
}

func extraTargetForOverride(
	ctx context.Context, api client.APIClient, key string, ov domain.ServiceObservabilityOverride, networks []string,
) (AlloyScrapeTarget, bool) {
	list, err := findServiceContainers(ctx, api, key, "", true)
	if err != nil || len(list) == 0 {
		return AlloyScrapeTarget{}, false
	}

	info, err := inspectContainer(ctx, api, orderRunningFirst(list)[0].ID)
	if err != nil {
		return AlloyScrapeTarget{}, false
	}

	if info.Config.Labels[labels.MetricsPortLabel] != "" {
		return AlloyScrapeTarget{}, false
	}

	port := int(ov.MetricsPort)
	if !hasContainerPort(info, port) {
		return AlloyScrapeTarget{}, false
	}

	ip, _ := containerIPAndNetwork(info, networks)
	if ip == "" {
		return AlloyScrapeTarget{}, false
	}

	path := ov.MetricsPath
	if path == "" {
		path = defaultMetricsPath
	}

	return AlloyScrapeTarget{
		Address: net.JoinHostPort(ip, strconv.Itoa(port)),
		Path:    path,
		Service: key,
	}, true
}

func (p *Plugin) applyAlloyToDaemon(
	ctx context.Context, api client.APIClient, desired string, force bool, networks []string,
) error {
	existing, err := findAlloyContainers(ctx, api)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if len(existing) == 0 {
		return createAndConfigureAlloy(ctx, api, desired, networks)
	}

	ordered := orderRunningFirst(existing)
	id := ordered[0].ID

	info, err := inspectContainer(ctx, api, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	desiredImage := resolveAlloyImage()
	if info.Config != nil && info.Config.Image != desiredImage && force {
		removeErr := api.ContainerRemove(ctx, id, container.RemoveOptions{Force: true, RemoveVolumes: true})
		if removeErr != nil {
			return rerrors.Wrap(removeErr, "error removing outdated Alloy container")
		}

		return createAndConfigureAlloy(ctx, api, desired, networks)
	}

	err = connectToNetworks(ctx, api, id, networks)
	if err != nil {
		return rerrors.Wrap(err)
	}

	current, _ := copyFromContainerFile(ctx, api, id, alloyConfigFilePath)
	running := info.State != nil && info.State.Running

	if running && !force && string(current) == desired {
		return nil
	}

	err = writeFileToContainer(ctx, api, id, alloyConfigDir, alloyConfigFileName, []byte(desired))
	if err != nil {
		return rerrors.Wrap(err)
	}

	if !running {
		err = api.ContainerStart(ctx, id, container.StartOptions{})
		if err != nil {
			return rerrors.Wrap(err, "error starting Alloy container")
		}
	} else {
		err = p.reloadAlloyConfig(ctx, api, id)
		if err != nil {
			rollbackAlloyConfig(ctx, api, id, current)

			return rerrors.Wrap(err)
		}
	}

	err = waitAlloyHealthy(ctx, api, id)
	if err != nil {
		if running {
			rollbackAlloyConfig(ctx, api, id, current)
		}

		return rerrors.Wrap(err)
	}

	return nil
}

func (p *Plugin) reloadAlloyConfig(ctx context.Context, api client.APIClient, id string) error {
	done, err := tryHTTPReload(ctx, api, id)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if done {
		return nil
	}

	if p.deps.RuntimeResolver != nil {
		rt, rtErr := p.deps.RuntimeResolver.Runtime(ctx, "")
		if rtErr == nil {
			sigErr := rt.Signal(ctx, id, "SIGHUP")
			if sigErr == nil {
				return nil
			}
		}
	}

	err = api.ContainerKill(ctx, id, "SIGHUP")
	if err != nil {
		return rerrors.Wrap(err, "error sending SIGHUP to Alloy")
	}

	return nil
}

func tryHTTPReload(ctx context.Context, api client.APIClient, id string) (bool, error) {
	info, err := api.ContainerInspect(ctx, id)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	baseURLs := alloyHTTPBaseURLs(info)
	if len(baseURLs) == 0 {
		return false, nil
	}

	var lastErr error

	for _, baseURL := range baseURLs {
		var done bool

		done, err = postAlloyReloadOnce(ctx, baseURL+"/-/reload")
		if err != nil {
			lastErr = err

			continue
		}

		if done {
			return true, nil
		}
	}

	if lastErr != nil {
		return false, rerrors.Wrap(lastErr)
	}

	log.Ctx(ctx).Debug().Msg("Alloy HTTP reload endpoint unreachable on all addresses, falling back to SIGHUP")

	return false, nil
}

func postAlloyReloadOnce(ctx context.Context, reloadURL string) (bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, alloyHTTPReqTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, reloadURL, nil)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	clientHTTP := &http.Client{Timeout: alloyHTTPReqTimeout}

	resp, err := clientHTTP.Do(req)
	if err != nil {
		return false, nil
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxReloadErrBodyBytes))

		return true, nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxReloadErrBodyBytes))

	return false, rerrors.Wrap(user_errors.ErrObservabilityAlloyApply,
		"Alloy rejected new config ("+strconv.Itoa(resp.StatusCode)+"): "+strings.TrimSpace(string(body)))
}

// alloyHTTPBaseURLs lists reachable bases for Alloy's HTTP server: published loopback works
// when Velez shares the daemon's network namespace, container IPs work when Velez itself is
// containerized and shares a Docker network with Alloy.
func alloyHTTPBaseURLs(info container.InspectResponse) []string {
	out := make([]string, 0)

	hostPort := publishedHostPort(info, domain.AlloyHttpPort)
	if hostPort != "" {
		out = append(out, "http://"+net.JoinHostPort(localhostIP, hostPort))
	}

	if info.NetworkSettings == nil {
		return out
	}

	seenIP := make(map[string]struct{}, len(info.NetworkSettings.Networks))

	for _, name := range orderedNetworkNames(info) {
		ep := info.NetworkSettings.Networks[name]
		if ep == nil || ep.IPAddress == "" {
			continue
		}

		if _, dup := seenIP[ep.IPAddress]; dup {
			continue
		}

		seenIP[ep.IPAddress] = struct{}{}
		out = append(out, "http://"+net.JoinHostPort(ep.IPAddress, strconv.Itoa(domain.AlloyHttpPort)))
	}

	return out
}

func waitAlloyHealthy(ctx context.Context, api client.APIClient, id string) error {
	deadline := time.Now().Add(alloyReadyTimeout)

	for time.Now().Before(deadline) {
		ok, err := alloyHealthyOnce(ctx, api, id)
		if err != nil {
			return rerrors.Wrap(err)
		}

		if ok {
			return nil
		}

		select {
		case <-ctx.Done():
			return rerrors.Wrap(ctx.Err())
		case <-time.After(alloyPollInterval):
		}
	}

	return rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "Alloy did not become healthy in time")
}

func alloyHealthyOnce(ctx context.Context, api client.APIClient, id string) (bool, error) {
	info, err := api.ContainerInspect(ctx, id)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if info.State == nil || !info.State.Running {
		return false, nil
	}

	baseURLs := alloyHTTPBaseURLs(info)
	if len(baseURLs) == 0 {
		return true, nil
	}

	for _, baseURL := range baseURLs {
		var ok bool

		ok, err = getAlloyHealthyOnce(ctx, baseURL+"/-/healthy")
		if err != nil {
			return false, rerrors.Wrap(err)
		}

		if ok {
			return true, nil
		}
	}

	return false, nil
}

func getAlloyHealthyOnce(ctx context.Context, healthURL string) (bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, alloyHealthReqTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, healthURL, nil)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	httpClient := &http.Client{Timeout: alloyHealthReqTimeout}

	resp, err := httpClient.Do(req)
	if err != nil {
		return false, nil
	}

	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxHealthBodyBytes))

	return resp.StatusCode == http.StatusOK, nil
}

func rollbackAlloyConfig(ctx context.Context, api client.APIClient, id string, previous []byte) {
	if len(previous) == 0 {
		return
	}

	err := writeFileToContainer(ctx, api, id, alloyConfigDir, alloyConfigFileName, previous)
	if err != nil {
		log.Ctx(ctx).Warn().Err(err).Msg("failed to roll back Alloy config file")

		return
	}

	_, _ = tryHTTPReload(ctx, api, id)
}

func createAndConfigureAlloy(ctx context.Context, api client.APIClient, desired string, networks []string) error {
	imageName := resolveAlloyImage()

	_, err := dockerutils.PullImage(ctx, api, imageName, false)
	if err != nil {
		return rerrors.Wrap(err, "error pulling Alloy image")
	}

	for _, netName := range networks {
		if netName == env.VervNetwork {
			err = dockerutils.CreateNetwork(ctx, api, netName)
			if err != nil {
				return rerrors.Wrap(err)
			}
		}
	}

	name := pickAlloyContainerName(ctx, api)
	ports := nat.PortSet{}
	bindings := nat.PortMap{}

	for _, pNum := range []int{domain.AlloyHttpPort, otlpGRPCPort, otlpHTTPPort} {
		np := nat.Port(strconv.Itoa(pNum) + "/tcp")

		ports[np] = struct{}{}
		bindings[np] = []nat.PortBinding{{HostIP: localhostIP}}
	}

	httpListenFlag := "--server.http.listen-addr=0.0.0.0:" + strconv.Itoa(domain.AlloyHttpPort)
	alloyCmd := []string{"run", alloyConfigFilePath, "--storage.path=" + alloyVolumeTarget, httpListenFlag}

	cfgSpec := &container.Config{
		Image:        imageName,
		Cmd:          alloyCmd,
		Labels:       alloyContainerLabels(),
		ExposedPorts: ports,
	}
	hostCfg := &container.HostConfig{
		Mounts: []mount.Mount{
			{Type: mount.TypeBind, Source: dockerSocketBindPath, Target: dockerSocketBindPath, ReadOnly: true},
			{Type: mount.TypeVolume, Source: alloyVolumeName, Target: alloyVolumeTarget},
		},
		PortBindings: bindings,
		RestartPolicy: container.RestartPolicy{
			Name: container.RestartPolicyUnlessStopped,
		},
	}
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{networks[0]: {}},
	}

	created, err := api.ContainerCreate(ctx, cfgSpec, hostCfg, netCfg, nil, name)
	if err != nil {
		return rerrors.Wrap(err, "error creating Alloy container")
	}

	cleanupOnFail := true
	defer func() {
		if cleanupOnFail {
			_ = api.ContainerRemove(ctx, created.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
		}
	}()

	err = writeFileToContainer(ctx, api, created.ID, alloyConfigDir, alloyConfigFileName, []byte(desired))
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = connectToNetworks(ctx, api, created.ID, networks[1:])
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = api.ContainerStart(ctx, created.ID, container.StartOptions{})
	if err != nil {
		return rerrors.Wrap(err, "error starting Alloy container")
	}

	err = waitAlloyHealthy(ctx, api, created.ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	cleanupOnFail = false

	return nil
}

func findAlloyContainers(ctx context.Context, api client.APIClient) ([]container.Summary, error) {
	list, err := listContainersByLabel(ctx, api, labels.AlloyCollectorLabel, "", false)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	exact := make([]container.Summary, 0, len(list))
	other := make([]container.Summary, 0, len(list))

	for _, item := range list {
		if item.Labels[labels.AlloyCollectorLabel] == "" {
			continue
		}

		if slices.Contains(item.Names, "/"+alloyContainerBaseName) {
			exact = append(exact, item)
		} else {
			other = append(other, item)
		}
	}

	return append(exact, other...), nil
}

func pickAlloyContainerName(ctx context.Context, api client.APIClient) string {
	_, err := api.ContainerInspect(ctx, alloyContainerBaseName)
	if err != nil {
		return alloyContainerBaseName
	}

	return alloyContainerBaseName + "_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
}

func alloyContainerLabels() map[string]string {
	return map[string]string{
		labels.AlloyCollectorLabel:   trueLabelValue,
		labels.PluginLabel:           domain.ObservabilityPluginName,
		labels.CreatedWithVelezLabel: trueLabelValue,
	}
}

func resolveAlloyImage() string {
	files, err := builtin.Read(alloyBuiltinName)
	if err != nil || len(files) == 0 {
		return alloyDefaultImage
	}

	desc, err := vervonomicon.Parse(files)
	if err != nil || desc.Deployment.App.Image == "" {
		return alloyDefaultImage
	}

	return desc.Deployment.App.Image
}

func ensureCadvisor(ctx context.Context, api client.APIClient) (string, string, error) {
	list, err := listContainersByLabel(ctx, api, CadvisorLabel, "", false)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	for _, item := range list {
		if item.Labels[CadvisorLabel] == "" {
			continue
		}

		if item.State != runningContainerState {
			err = api.ContainerStart(ctx, item.ID, container.StartOptions{})
			if err != nil {
				return "", "", rerrors.Wrap(err, "error starting cAdvisor")
			}
		}

		info, insErr := api.ContainerInspect(ctx, item.ID)
		if insErr != nil {
			return "", "", rerrors.Wrap(insErr)
		}

		ip, netName := containerIPAndNetwork(info, []string{env.VervNetwork})
		if ip == "" {
			return "", "", rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "cAdvisor has no IP")
		}

		return net.JoinHostPort(ip, strconv.Itoa(cadvisorPort)), netName, nil
	}

	_, err = dockerutils.PullImage(ctx, api, cadvisorImage, false)
	if err != nil {
		return "", "", rerrors.Wrap(err, "error pulling cAdvisor image")
	}

	np := nat.Port(strconv.Itoa(cadvisorPort) + "/tcp")
	cfgSpec := &container.Config{
		Image: cadvisorImage,
		Cmd:   []string{"--docker_only=true"},
		Labels: map[string]string{
			CadvisorLabel:                trueLabelValue,
			labels.PluginLabel:           domain.ObservabilityPluginName,
			labels.CreatedWithVelezLabel: trueLabelValue,
		},
		ExposedPorts: nat.PortSet{np: struct{}{}},
	}
	hostCfg := &container.HostConfig{
		Mounts: []mount.Mount{
			{Type: mount.TypeBind, Source: "/", Target: "/rootfs", ReadOnly: true},
			{Type: mount.TypeBind, Source: "/var/run", Target: "/var/run", ReadOnly: true},
			{Type: mount.TypeBind, Source: "/sys", Target: "/sys", ReadOnly: true},
			{Type: mount.TypeBind, Source: "/var/lib/docker", Target: "/var/lib/docker", ReadOnly: true},
		},
		RestartPolicy: container.RestartPolicy{
			Name: container.RestartPolicyUnlessStopped,
		},
	}
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{env.VervNetwork: {}},
	}

	name := "velez_observability_cadvisor"

	_, nameInspectErr := api.ContainerInspect(ctx, name)
	if nameInspectErr == nil {
		name = name + "_" + uuid.NewString()[:8]
	}

	created, err := api.ContainerCreate(ctx, cfgSpec, hostCfg, netCfg, nil, name)
	if err != nil {
		return "", "", rerrors.Wrap(err, "error creating cAdvisor container")
	}

	err = api.ContainerStart(ctx, created.ID, container.StartOptions{})
	if err != nil {
		return "", "", rerrors.Wrap(err, "error starting cAdvisor container")
	}

	info, err := api.ContainerInspect(ctx, created.ID)
	if err != nil {
		return "", "", rerrors.Wrap(err)
	}

	ip, netName := containerIPAndNetwork(info, []string{env.VervNetwork})

	return net.JoinHostPort(ip, strconv.Itoa(cadvisorPort)), netName, nil
}

func removeManagedCadvisor(ctx context.Context, api client.APIClient) {
	list, err := listContainersByLabel(ctx, api, CadvisorLabel, "", false)
	if err != nil {
		return
	}

	for _, item := range list {
		if item.Labels[CadvisorLabel] != "" {
			_ = api.ContainerRemove(ctx, item.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
		}
	}
}

func connectToNetworks(ctx context.Context, api client.APIClient, containerID string, networks []string) error {
	for _, netName := range dedupeStrings(networks) {
		err := connectContainerToNetwork(ctx, api, containerID, netName)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	return nil
}

func writeFileToContainer(
	ctx context.Context, api client.APIClient, id, dirPath, fileName string, content []byte,
) error {
	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)
	hdr := &tar.Header{
		Name: fileName,
		Mode: configFilePerm,
		Size: int64(len(content)),
	}

	err := tw.WriteHeader(hdr)
	if err != nil {
		return rerrors.Wrap(err)
	}

	_, err = tw.Write(content)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = tw.Close()
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = api.CopyToContainer(ctx, id, dirPath, bytes.NewReader(buf.Bytes()), container.CopyToContainerOptions{})
	if err != nil {
		return rerrors.Wrap(err, "error copying config into container")
	}

	return nil
}

func copyFromContainerFile(ctx context.Context, api client.APIClient, id, path string) ([]byte, error) {
	rc, _, err := api.CopyFromContainer(ctx, id, path)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	defer func() { _ = rc.Close() }()

	tr := tar.NewReader(rc)
	for {
		hdr, nextErr := tr.Next()
		if nextErr != nil {
			break
		}

		if hdr.Typeflag == tar.TypeReg {
			data, readErr := io.ReadAll(tr)
			if readErr != nil {
				return nil, rerrors.Wrap(readErr)
			}

			return data, nil
		}
	}

	return nil, rerrors.Wrap(user_errors.ErrObservabilityAlloyApply, "config file not found in tar stream")
}

func appendIfPresent(list []string, item string) []string {
	if item == "" {
		return list
	}

	return append(list, item)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))

	for _, s := range in {
		if s == "" {
			continue
		}

		if _, ok := seen[s]; ok {
			continue
		}

		seen[s] = struct{}{}
		out = append(out, s)
	}

	return out
}
