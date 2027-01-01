package observability

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/service_manager/pgaas/pgdeploy"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (p *Plugin) ApplyPgMetrics(ctx context.Context, name string, enabled bool) error {
	pgFullName := pgFullServiceName(name)

	store, err := p.obsStorage()
	if err != nil {
		return rerrors.Wrap(err)
	}

	api, err := p.dockerAPI()
	if err != nil {
		return rerrors.Wrap(err)
	}

	ov, err := store.GetServiceOverride(ctx, pgFullName)
	if err != nil {
		return rerrors.Wrap(err, "error reading pg service observability override")
	}

	ov = cloneOverrideValue(ov)

	enablePtr := enabled

	ov.MetricsPortEnabled = &enablePtr
	ov.MetricsPort = domain.PostgresExporterPort
	ov.MetricsPath = defaultMetricsPath

	if enabled {
		err = p.ensureExporterForPGName(ctx, api, pgFullName)
		if err != nil {
			return rerrors.Wrap(err, "error ensuring postgres exporter")
		}
	} else {
		err = removeExportersForPG(ctx, api, pgFullName)
		if err != nil {
			return rerrors.Wrap(err, "error removing postgres exporter")
		}
	}

	_, err = store.UpsertServiceOverride(ctx, pgFullName, ov)
	if err != nil {
		return rerrors.Wrap(err, "error persisting pg metrics override")
	}

	err = p.ApplyAlloy(ctx, true)
	if err != nil {
		return rerrors.Wrap(err, "error applying Alloy after pg metrics change")
	}

	return nil
}

func (p *Plugin) ensureExporterForPGName(ctx context.Context, api client.APIClient, pgFullName string) error {
	roots, err := findPgRootContainers(ctx, api, pgFullName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if len(roots) == 0 {
		return rerrors.Wrap(user_errors.ErrObservabilityTargetNotFound, "postgres AAS service "+pgFullName+" not found")
	}

	ordered := orderRunningFirst(roots)

	info, err := inspectContainer(ctx, api, ordered[0].ID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	err = ensurePgExporter(ctx, api, info, pgFullName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func findPgRootContainers(
	ctx context.Context, api client.APIClient, pgFullName string,
) ([]container.Summary, error) {
	var (
		list []container.Summary
		err  error
	)

	if pgFullName != "" {
		list, err = listContainersByLabel(ctx, api, labels.VervServiceLabel, pgFullName, false)
	} else {
		list, err = listContainersByLabel(ctx, api, labels.PgaasInstanceLabel, "", false)
	}

	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := make([]container.Summary, 0, len(list))

	for _, item := range list {
		if item.Labels[labels.PgaasInstanceLabel] == "" {
			continue
		}

		if item.Labels[labels.PostgresExporterLabel] != "" || item.Labels[ExporterForLabel] != "" {
			continue
		}

		if item.Labels[labels.Sidecar] == sidecarTrueValue {
			continue
		}

		if pgFullName != "" && item.Labels[labels.VervServiceLabel] != pgFullName {
			continue
		}

		out = append(out, item)
	}

	return out, nil
}

func findExportersForPG(ctx context.Context, api client.APIClient, pgFullName string) ([]container.Summary, error) {
	list, err := listContainersByLabel(ctx, api, labels.PostgresExporterLabel, trueLabelValue, false)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	out := make([]container.Summary, 0, len(list))

	for _, item := range list {
		if item.Labels[labels.PostgresExporterLabel] == "" {
			continue
		}

		if pgFullName != "" && item.Labels[ExporterForLabel] != pgFullName {
			continue
		}

		out = append(out, item)
	}

	return out, nil
}

func removeExportersForPG(ctx context.Context, api client.APIClient, pgFullName string) error {
	list, err := findExportersForPG(ctx, api, pgFullName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	for _, item := range list {
		opts := container.RemoveOptions{Force: true, RemoveVolumes: true}

		removeErr := api.ContainerRemove(ctx, item.ID, opts)
		if removeErr != nil {
			return rerrors.Wrap(removeErr, "error removing postgres exporter container")
		}
	}

	return nil
}

func ensurePgExporter(
	ctx context.Context, api client.APIClient, pgInfo container.InspectResponse, pgFullName string,
) error {
	dsn, err := buildPostgresExporterDSN(pgInfo)
	if err != nil {
		return rerrors.Wrap(err)
	}

	networks := orderedNetworkNames(pgInfo)
	if len(networks) == 0 {
		err = dockerutils.CreateNetwork(ctx, api, env.VervNetwork)
		if err != nil {
			return rerrors.Wrap(err)
		}

		networks = []string{env.VervNetwork}
	}

	networkIPs := pgContainerNetworkIPs(pgInfo)
	pgIP := firstNonEmptyIP(networkIPs, networks)

	if pgIP == "" {
		return rerrors.Wrap(user_errors.ErrObservabilityExporterFailed, "postgres container has no reachable IP")
	}

	dsn = rebuildDSNHost(dsn, net.JoinHostPort(pgIP, strconv.Itoa(pgdeploy.DefaultPort)))

	exporterLabels := map[string]string{
		labels.PostgresExporterLabel: trueLabelValue,
		ExporterForLabel:             pgFullName,
		labels.MetricsPortLabel:      strconv.Itoa(domain.PostgresExporterPort),
		labels.MetricsPathLabel:      defaultMetricsPath,
		labels.PluginLabel:           domain.ObservabilityPluginName,
		labels.Sidecar:               sidecarTrueValue,
		labels.CreatedWithVelezLabel: trueLabelValue,
	}
	if suffix := pgInfo.Config.Labels[labels.SuffixLabel]; suffix != "" {
		exporterLabels[labels.SuffixLabel] = suffix
	}

	existing, err := findExportersForPG(ctx, api, pgFullName)
	if err != nil {
		return rerrors.Wrap(err)
	}

	keptID := ""

	for _, ex := range existing {
		if keptID == "" && exporterMatches(ctx, api, ex.ID, dsn, networks) {
			keptID = ex.ID

			continue
		}

		opts := container.RemoveOptions{Force: true, RemoveVolumes: true}

		err = api.ContainerRemove(ctx, ex.ID, opts)
		if err != nil {
			return rerrors.Wrap(err, "error replacing postgres exporter container")
		}
	}

	if keptID != "" {
		return reuseKeptExporter(ctx, api, keptID, networks)
	}

	return createPgExporterContainer(ctx, api, pgExporterImageSpec(dsn, exporterLabels), networks)
}

func reuseKeptExporter(ctx context.Context, api client.APIClient, keptID string, networks []string) error {
	info, err := api.ContainerInspect(ctx, keptID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if info.State != nil && !info.State.Running {
		err = api.ContainerStart(ctx, keptID, container.StartOptions{})
		if err != nil {
			return rerrors.Wrap(err, "error starting existing postgres exporter")
		}
	}

	err = connectToNetworks(ctx, api, keptID, networks)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

type pgExporterContainerSpec struct {
	image  string
	labels map[string]string
	env    []string
}

func pgExporterImageSpec(dsn string, lbls map[string]string) pgExporterContainerSpec {
	return pgExporterContainerSpec{
		image:  pgExporterImage,
		labels: lbls,
		env:    []string{"DATA_SOURCE_NAME=" + dsn},
	}
}

func createPgExporterContainer(
	ctx context.Context, api client.APIClient, spec pgExporterContainerSpec, networks []string,
) error {
	_, err := dockerutils.PullImage(ctx, api, spec.image, false)
	if err != nil {
		return rerrors.Wrap(err, "error pulling postgres exporter image")
	}

	port := nat.Port(strconv.Itoa(domain.PostgresExporterPort) + "/tcp")
	cfgSpec := &container.Config{
		Image:        spec.image,
		Env:          spec.env,
		Labels:       spec.labels,
		ExposedPorts: nat.PortSet{port: {}},
	}
	hostCfg := &container.HostConfig{
		PortBindings: nat.PortMap{port: {{HostIP: localhostIP}}},
		RestartPolicy: container.RestartPolicy{
			Name: container.RestartPolicyUnlessStopped,
		},
	}
	netCfg := &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			networks[0]: {},
		},
	}

	name := pgExporterContainerName(pgFullNameFromLabels(spec.labels))

	created, err := api.ContainerCreate(ctx, cfgSpec, hostCfg, netCfg, nil, name)
	if err != nil {
		return rerrors.Wrap(err, "error creating postgres exporter container")
	}

	for _, netName := range networks[1:] {
		err = connectContainerToNetwork(ctx, api, created.ID, netName)
		if err != nil {
			return rerrors.Wrap(err)
		}
	}

	err = api.ContainerStart(ctx, created.ID, container.StartOptions{})
	if err != nil {
		return rerrors.Wrap(err, "error starting postgres exporter container")
	}

	return nil
}

func pgExporterContainerName(pgFullName string) string {
	base := strings.TrimPrefix(pgFullName, labels.PgaasNamePrefix)
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == '-':
			return r
		default:
			return '_'
		}
	}, base)

	return "velez_pg_exporter_" + cleaned
}

func pgFullNameFromLabels(lbls map[string]string) string {
	return lbls[ExporterForLabel]
}

func buildPostgresExporterDSN(pgInfo container.InspectResponse) (string, error) {
	envMap := envSliceToMap(pgInfo.Config.Env)
	pw := envMap["POSTGRES_PASSWORD"]

	if pw == "" {
		return "", rerrors.Wrap(user_errors.ErrObservabilityExporterFailed, "POSTGRES_PASSWORD missing on postgres container")
	}

	user := envMap["POSTGRES_USER"]
	if user == "" {
		user = "postgres"
	}

	dbName := envMap["POSTGRES_DB"]
	if dbName == "" {
		dbName = "postgres"
	}

	u := &url.URL{
		Scheme:   "postgresql",
		User:     url.UserPassword(user, pw),
		Host:     net.JoinHostPort("placeholder", strconv.Itoa(pgdeploy.DefaultPort)),
		Path:     "/" + dbName,
		RawQuery: "sslmode=disable",
	}

	return u.String(), nil
}

func rebuildDSNHost(dsn, hostPort string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return dsn
	}

	u.Host = hostPort

	return u.String()
}

func envSliceToMap(envs []string) map[string]string {
	out := make(map[string]string, len(envs))
	for _, kv := range envs {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			out[k] = v
		}
	}

	return out
}

func pgContainerNetworkIPs(info container.InspectResponse) map[string]string {
	out := map[string]string{}
	if info.NetworkSettings == nil {
		return out
	}

	for name, ep := range info.NetworkSettings.Networks {
		if ep != nil {
			out[name] = ep.IPAddress
		}
	}

	return out
}

func firstNonEmptyIP(ipByNet map[string]string, order []string) string {
	for _, name := range order {
		if ip := ipByNet[name]; ip != "" {
			return ip
		}
	}

	return ""
}

func orderedNetworkNames(info container.InspectResponse) []string {
	if info.NetworkSettings == nil {
		return nil
	}

	names := make([]string, 0, len(info.NetworkSettings.Networks))
	for name := range info.NetworkSettings.Networks {
		names = append(names, name)
	}

	slices.Sort(names)

	if slices.Contains(names, env.VervNetwork) {
		rest := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == env.VervNetwork })

		return append([]string{env.VervNetwork}, rest...)
	}

	return names
}

func connectContainerToNetwork(ctx context.Context, api client.APIClient, containerID, networkName string) error {
	if networkName == "" {
		return nil
	}

	info, err := api.ContainerInspect(ctx, containerID)
	if err != nil {
		return rerrors.Wrap(err)
	}

	if info.NetworkSettings != nil {
		if ep := info.NetworkSettings.Networks[networkName]; ep != nil {
			return nil
		}
	}

	err = api.NetworkConnect(ctx, networkName, containerID, &network.EndpointSettings{})
	if err != nil {
		return rerrors.Wrap(err, "error connecting container to network "+networkName)
	}

	return nil
}

func exporterMatches(ctx context.Context, api client.APIClient, id, dsn string, networks []string) bool {
	info, err := api.ContainerInspect(ctx, id)
	if err != nil || info.Config == nil {
		return false
	}

	if info.Config.Image != pgExporterImage {
		return false
	}

	envMap := envSliceToMap(info.Config.Env)
	if envMap["DATA_SOURCE_NAME"] != dsn {
		return false
	}

	for _, netName := range networks {
		if info.NetworkSettings == nil || info.NetworkSettings.Networks[netName] == nil {
			return false
		}
	}

	return true
}

func (p *Plugin) reconcilePgExporters(
	ctx context.Context, api client.APIClient, cfg domain.ObservabilityConfig,
	overrides domain.ServiceObservabilityOverrides,
) error {
	if !isLinkLinked(cfg.MetricsLink) {
		return nil
	}

	pgRoots, err := findPgRootContainers(ctx, api, "")
	if err != nil {
		return rerrors.Wrap(err)
	}

	byService := map[string]string{}

	for _, root := range orderRunningFirst(pgRoots) {
		name := root.Labels[labels.VervServiceLabel]
		if name == "" {
			continue
		}

		if _, seen := byService[name]; !seen {
			byService[name] = root.ID
		}
	}

	var errs []string

	for pgName, id := range byService {
		ov := overrides[pgName]
		if ov.MetricsPortEnabled != nil && !*ov.MetricsPortEnabled {
			err = removeExportersForPG(ctx, api, pgName)
			if err != nil {
				errs = append(errs, pgName+": "+err.Error())
			}

			continue
		}

		info, insErr := inspectContainer(ctx, api, id)
		if insErr != nil {
			errs = append(errs, pgName+": "+insErr.Error())

			continue
		}

		expErr := ensurePgExporter(ctx, api, info, pgName)
		if expErr != nil {
			errs = append(errs, pgName+": "+expErr.Error())
		}
	}

	exporters, exErr := findExportersForPG(ctx, api, "")
	if exErr != nil {
		errs = append(errs, exErr.Error())
	} else {
		for _, ex := range exporters {
			targetPG := ex.Labels[ExporterForLabel]
			if _, alive := byService[targetPG]; !alive {
				removeErr := api.ContainerRemove(ctx, ex.ID, container.RemoveOptions{Force: true, RemoveVolumes: true})
				if removeErr != nil {
					errs = append(errs, "orphan exporter: "+removeErr.Error())
				}
			}
		}
	}

	if len(errs) > 0 {
		return rerrors.Wrap(user_errors.ErrObservabilityExporterFailed, strings.Join(errs, "; "))
	}

	return nil
}
