package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/docker/docker/api/types/container"
	"github.com/google/uuid"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/network_owner"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

const (
	couchdbBackendsMetaPendingPath = domain.HaproxyBackendsMetaPath + ".pending"
	couchdbBackendsMetaInstallPath = domain.HaproxyBackendsMetaPath + ".next"

	couchdbHaproxyTemplateText = `defaults
    mode http
    timeout connect 5s
    timeout http-request 30s
    timeout client 300s
    timeout server 300s

listen couchdb
    bind *:{{.Port}}
    option httpchk GET /_up
    http-check expect status 200
{{- if .IsBalanced}}
    balance roundrobin
{{- end}}
{{- range .Backends}}
    server {{.Name}} {{.Address}} check{{if .IsBackup}} backup{{end}}
{{- end}}
`

	couchdbHttpProbeScript = `exec 3<>/dev/tcp/"$1"/"$2"
printf 'GET /_up HTTP/1.0\r\nHost: localhost\r\n\r\n' >&3
IFS= read -r status <&3
case "$status" in *" 200 "*) exit 0 ;; *) exit 1 ;; esac`
)

var couchdbHaproxyTemplate = template.Must(template.New("couchdb-haproxy.cfg").Parse(couchdbHaproxyTemplateText))

type couchdbBackendMeta struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Role    int32  `json:"role"`
}

type couchdbBackendsMeta struct {
	Active   string               `json:"active"`
	Backends []couchdbBackendMeta `json:"backends"`
}

func couchdbServersForActive(meta couchdbBackendsMeta, activeName string) ([]haproxyBackend, error) {
	if activeName == "" {
		return nil, rerrors.Wrap(user_errors.ErrHaproxyCouchdbBackendNotFound)
	}

	servers := make([]haproxyBackend, 0, len(meta.Backends))
	isFound := false

	for _, item := range meta.Backends {
		if item.Name == activeName {
			isFound = true
		}

		role := velez_api.CouchdbBackend_Role(item.Role)
		server := haproxyBackend{
			Name:       item.Name,
			Address:    item.Address,
			IsBalanced: role == velez_api.CouchdbBackend_BALANCED,
		}

		if role != velez_api.CouchdbBackend_BALANCED {
			server.IsBackup = item.Name != activeName
		}

		servers = append(servers, server)
	}

	if !isFound {
		return nil, rerrors.Wrap(user_errors.ErrHaproxyCouchdbBackendNotFound)
	}

	return servers, nil
}

func renderCouchdbHaproxyConfig(port uint32, meta couchdbBackendsMeta) ([]byte, error) {
	if port == 0 || port > domain.HaproxyMaxPort {
		return nil, rerrors.Wrap(user_errors.ErrHaproxyInvalidPort)
	}

	servers, err := couchdbServersForActive(meta, meta.Active)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	params := struct {
		Port       uint32
		Backends   []haproxyBackend
		IsBalanced bool
	}{
		Port:       port,
		Backends:   servers,
		IsBalanced: metaHasBalanced(servers),
	}

	var config bytes.Buffer

	err = couchdbHaproxyTemplate.Execute(&config, params)
	if err != nil {
		return nil, rerrors.Wrap(err, "error rendering CouchDB HAProxy config")
	}

	return config.Bytes(), nil
}

func metaHasBalanced(servers []haproxyBackend) bool {
	for _, server := range servers {
		if server.IsBalanced {
			return true
		}
	}

	return false
}

func (j *deployHaproxyJob) prepareCouchdbConfig(
	ctx context.Context, port uint32,
) ([]byte, []byte, []string, error) {
	backends := j.request.GetCouchdbBackends()
	if len(backends) == 0 {
		return nil, nil, nil, user_errors.New("Add at least one CouchDB backend")
	}

	names := make(map[string]struct{}, len(backends))
	metas := make([]couchdbBackendMeta, 0, len(backends))

	var networkIds []string

	for index, backend := range backends {
		name := backend.GetName()
		if !haproxyMasterNamePattern.MatchString(name) {
			return nil, nil, nil, user_errors.New("Enter a valid CouchDB backend name")
		}

		if _, exists := names[name]; exists {
			return nil, nil, nil, user_errors.New("CouchDB backend names must be unique")
		}

		names[name] = struct{}{}

		role := backend.GetRole()
		if (index == 0 && role != velez_api.CouchdbBackend_PRIMARY) ||
			(index != 0 && role != velez_api.CouchdbBackend_BACKUP && role != velez_api.CouchdbBackend_BALANCED) {
			return nil, nil, nil, user_errors.New(
				"The first backend must be active. Choose backup or balanced for each additional backend.",
			)
		}

		if backend.GetConnectionTarget().GetTailscaleEndpoint() != nil && j.request.GetSidecarContainerId() == "" {
			return nil, nil, nil, user_errors.New("Set up a VCN sidecar before adding a Tailscale backend")
		}

		server, err := resolveCouchdbHaproxyBackend(ctx, j.runtimes, backend, j.request.GetEnvironment())
		if err != nil {
			return nil, nil, nil, rerrors.Wrap(err, "error resolving CouchDB backend "+name)
		}

		metas = append(metas, couchdbBackendMeta{Name: name, Address: server.Address, Role: int32(role)})

		if server.network.Id != "" && !slices.Contains(networkIds, server.network.Id) {
			networkIds = append(networkIds, server.network.Id)
		}
	}

	meta := couchdbBackendsMeta{Active: backends[0].GetName(), Backends: metas}

	config, err := renderCouchdbHaproxyConfig(port, meta)
	if err != nil {
		return nil, nil, nil, rerrors.Wrap(err)
	}

	metaContent, err := json.Marshal(meta)
	if err != nil {
		return nil, nil, nil, rerrors.Wrap(err, "error encoding CouchDB backends metadata")
	}

	return config, metaContent, networkIds, nil
}

func resolveCouchdbHaproxyBackend(
	ctx context.Context,
	runtimes container_runtime.RuntimeResolver,
	backend *velez_api.CouchdbBackend,
	environment string,
) (haproxyBackend, error) {
	if backend == nil {
		return haproxyBackend{}, rerrors.Wrap(user_errors.ErrHaproxyCouchdbBackendNotFound)
	}

	resolved := haproxyBackend{Name: backend.GetName(), IsBackup: backend.GetRole() == velez_api.CouchdbBackend_BACKUP}

	target := backend.GetConnectionTarget()
	if backend.Environment != nil {
		environment = backend.GetEnvironment()
	}

	switch source := backend.GetSource().(type) {
	case *velez_api.CouchdbBackend_VelezService:
		if target.GetPublicEndpoint() != nil || target.GetTailscaleEndpoint() != nil {
			return haproxyBackend{}, user_errors.New("Velez CouchDB services use their Docker network")
		}

		err := resolveManagedCouchdbBackend(ctx, runtimes, &resolved, source.VelezService, environment, target)
		if err != nil {
			return haproxyBackend{}, rerrors.Wrap(err)
		}
	case *velez_api.CouchdbBackend_Endpoint:
		err := resolveOwnCouchdbBackend(ctx, runtimes, &resolved, source.Endpoint, environment, target)
		if err != nil {
			return haproxyBackend{}, rerrors.Wrap(err)
		}
	default:
		return haproxyBackend{}, user_errors.New("Select a CouchDB service or enter a server address")
	}

	resolved.Address = net.JoinHostPort(resolved.host, strconv.FormatUint(uint64(resolved.port), 10))

	return resolved, nil
}

func resolveManagedCouchdbBackend(
	ctx context.Context,
	runtimes container_runtime.RuntimeResolver,
	resolved *haproxyBackend,
	serviceName string,
	environment string,
	target *velez_api.HaproxyConnectionTarget,
) error {
	runtime, err := runtimes.Runtime(ctx, environment)
	if err != nil {
		return rerrors.Wrap(err, "error resolving HAProxy container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: serviceName}}

	containers, err := runtime.ListContainers(ctx, listReq)
	if err != nil {
		return rerrors.Wrap(err, "error listing CouchDB containers")
	}

	for _, summary := range containers {
		if summary.State != dockerContainerStatusRunning {
			continue
		}

		info, isFound, inspectErr := runtime.Inspect(ctx, summary.ID)
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr, "error inspecting CouchDB container")
		}

		if !isFound || info.HostConfig == nil {
			continue
		}

		lookupName := serviceName
		netInfo := info

		if strings.HasPrefix(string(info.HostConfig.NetworkMode), networkModeOfPrefix) {
			ownerId, ownerErr := resolveNetworkOwnerId(ctx, runtime, info.ID)
			if ownerErr != nil {
				return rerrors.Wrap(ownerErr)
			}

			ownerInfo, ownerFound, ownerInspectErr := runtime.Inspect(ctx, ownerId)
			if ownerInspectErr != nil || !ownerFound {
				return user_errors.New("Could not inspect the network container of the CouchDB service")
			}

			netInfo = ownerInfo
			lookupName = strings.TrimPrefix(ownerInfo.Name, "/")
		}

		shared := findHaproxyDockerTarget(ctx, runtime, netInfo, lookupName, target.GetDockerNetwork())
		if shared.network != "" {
			networkInfo, netErr := runtime.InspectNetwork(ctx, shared.networkId)
			if netErr != nil {
				return rerrors.Wrap(netErr, "error inspecting shared Docker network")
			}

			resolved.network = networkInfo
			resolved.host = shared.host
			resolved.port = domain.HaproxyDefaultCouchdbPort
			resolved.containerId = summary.ID

			return nil
		}
	}

	return user_errors.New("No running CouchDB container shares a Docker network with this HAProxy")
}

func resolveNetworkOwnerId(
	ctx context.Context,
	runtime container_runtime.ContainerRuntime,
	containerId string,
) (string, error) {
	all, err := runtime.ListAllContainers(ctx, 0)
	if err != nil {
		return "", rerrors.Wrap(err, "error listing containers for network owner")
	}

	owners := network_owner.OwnerIds(all)
	if ownerId, isShared := owners[containerId]; isShared {
		return ownerId, nil
	}

	return containerId, nil
}

func resolveOwnCouchdbBackend(
	ctx context.Context,
	runtimes container_runtime.RuntimeResolver,
	resolved *haproxyBackend,
	endpoint *velez_api.HaproxyConnectionTarget_Endpoint,
	environment string,
	target *velez_api.HaproxyConnectionTarget,
) error {
	host := endpoint.GetHost()

	ip, err := netip.ParseAddr(host)
	if (err != nil || ip.Zone() != "") && !haproxyMasterNamePattern.MatchString(host) {
		return user_errors.New("Enter a valid CouchDB host")
	}

	port := endpoint.GetPort()
	if port == 0 || port > domain.HaproxyMaxPort {
		return user_errors.New("Enter a CouchDB port between 1 and 65535")
	}

	if target.GetPublicEndpoint() != nil || target.GetTailscaleEndpoint() != nil {
		if target.DockerNetwork != nil ||
			(target.GetPublicEndpoint() != nil && target.GetTailscaleEndpoint() != nil) {
			return user_errors.New("Choose one CouchDB connection target")
		}

		configured := target.GetPublicEndpoint()
		if configured == nil {
			configured = target.GetTailscaleEndpoint()
		}

		if configured.GetHost() != host || configured.GetPort() != port {
			return user_errors.New("CouchDB source and connection target must use the same address")
		}
	}

	resolved.host = host
	resolved.port = port

	if target != nil && target.DockerNetwork != nil {
		networkName := target.GetDockerNetwork()
		if networkName == "" {
			return user_errors.New("Select a Docker network")
		}

		runtime, resolveErr := runtimes.Runtime(ctx, environment)
		if resolveErr != nil {
			return rerrors.Wrap(resolveErr, "error resolving HAProxy container runtime")
		}

		resolved.network, err = runtime.InspectNetwork(ctx, networkName)
		if err != nil {
			return rerrors.Wrap(err, "error inspecting Docker network")
		}

		if resolved.network.IsSystem || !resolved.network.IsIccEnabled {
			return user_errors.New("Select a Docker network that allows container communication")
		}
	}

	return nil
}

func ValidateCouchdbBackend(
	ctx context.Context,
	runtimes container_runtime.RuntimeResolver,
	docker node_clients.Docker,
	req *velez_api.ValidateCouchdbBackend_Request,
) error {
	ctx, cancel := context.WithTimeout(ctx, pgBackendProbeTimeout)
	defer cancel()

	backend := req.GetBackend()

	resolved, err := resolveCouchdbHaproxyBackend(ctx, runtimes, backend, "")
	if err != nil {
		return rerrors.Wrap(err)
	}

	mode := container.NetworkMode("bridge")
	if resolved.network.DockerName != "" {
		mode = container.NetworkMode(resolved.network.DockerName)
	}

	if backend.GetConnectionTarget().GetTailscaleEndpoint() != nil {
		sidecar, inspectErr := inspectHaproxySidecar(ctx, runtimes, req.GetSidecarContainerId(), "")
		if inspectErr != nil {
			return rerrors.Wrap(inspectErr)
		}

		mode = container.NetworkMode(networkModeOfPrefix + sidecar.ID)
	}

	runtime, err := runtimes.Runtime(ctx, "")
	if err != nil {
		return rerrors.Wrap(err, "error resolving HAProxy container runtime")
	}

	return runCouchdbHaproxyProbe(ctx, runtime, docker, resolved, mode)
}

func runCouchdbHaproxyProbe(
	ctx context.Context,
	runtime container_runtime.ContainerRuntime,
	docker node_clients.Docker,
	backend haproxyBackend,
	mode container.NetworkMode,
) error {
	_, err := runtime.PullImage(ctx, replicationExecutorImage)
	if err != nil {
		return rerrors.Wrap(err, "error pulling probe image")
	}

	config := &container.Config{
		Image: replicationExecutorImage,
		Cmd:   []string{containerSleepCommand, containerSleepDuration},
	}
	host := &container.HostConfig{NetworkMode: mode}
	req := container_runtime.ContainerCreateRequest{
		Config:        &container_runtime.ContainerConfig{Config: config},
		HostConfig:    &container_runtime.HostConfig{HostConfig: host},
		ContainerName: "velez-couchdb-probe-" + uuid.NewString(),
	}

	created, err := runtime.ContainerCreate(ctx, req)
	if err != nil {
		return rerrors.Wrap(err, "error creating CouchDB probe container")
	}

	defer removeHaproxyProbe(ctx, runtime, created.ID)

	start := container.StartOptions{}

	err = docker.Client().ContainerStart(ctx, created.ID, start)
	if err != nil {
		return rerrors.Wrap(err, "error starting CouchDB probe container")
	}

	cmd := []string{
		"timeout", "10", "bash", pgBackupShellOptions, couchdbHttpProbeScript, "probe",
		backend.host, strconv.FormatUint(uint64(backend.port), 10),
	}
	opts := container.ExecOptions{Cmd: cmd, AttachStdout: true, AttachStderr: true}

	_, exit, err := runtime.Exec(ctx, created.ID, opts)
	if err != nil {
		return rerrors.Wrap(err, "could not run CouchDB HTTP check")
	}

	if exit != 0 {
		return user_errors.New("CouchDB did not answer HTTP 200 on /_up. Check the network and port.")
	}

	return nil
}

type stageCouchdbHaproxyConfigJob struct {
	payload        *velez_api.SelectHaproxyMasterTaskPayload
	runtimes       container_runtime.RuntimeResolver
	configResolver service.ServiceConfigResolver
}

func (j *stageCouchdbHaproxyConfigJob) Do(ctx context.Context) error {
	runtime, err := j.runtimes.Runtime(ctx, j.payload.GetEnvironment())
	if err != nil {
		return rerrors.Wrap(err, "error resolving HAProxy container runtime")
	}

	containerId := j.payload.GetContainerId()

	metaRaw, err := runtime.CopyFromContainer(ctx, containerId, domain.HaproxyBackendsMetaPath)
	if err != nil {
		return rerrors.Wrap(err, "error reading CouchDB backends metadata")
	}

	var meta couchdbBackendsMeta

	err = json.Unmarshal(metaRaw, &meta)
	if err != nil {
		return rerrors.Wrap(err, "error decoding CouchDB backends metadata")
	}

	meta.Active = j.payload.GetRequest().GetCouchdbBackendName()

	config, err := renderCouchdbHaproxyConfig(j.payload.GetPort(), meta)
	if err != nil {
		return rerrors.Wrap(err)
	}

	metaContent, err := json.Marshal(meta)
	if err != nil {
		return rerrors.Wrap(err, "error encoding CouchDB backends metadata")
	}

	request := &velez_api.CreateSmerd_Request{}

	err = j.configResolver.WriteFile(ctx, request, haproxyPendingConfigPath, config)
	if err != nil {
		return rerrors.Wrap(err, "error preparing HAProxy config")
	}

	for _, file := range request.GetPlain() {
		err = runtime.CopyToContainer(ctx, containerId, file.GetPath(), file.GetContent(), modeHaproxyConfig)
		if err != nil {
			return rerrors.Wrap(err, "error staging HAProxy config")
		}
	}

	err = runtime.CopyToContainer(ctx, containerId, couchdbBackendsMetaPendingPath, metaContent, modeHaproxyConfig)
	if err != nil {
		return rerrors.Wrap(err, "error staging CouchDB backends metadata")
	}

	return nil
}
