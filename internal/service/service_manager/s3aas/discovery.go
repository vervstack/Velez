package s3aas

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/garage"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/cluster/env"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	observed "go.vervstack.ru/Velez/internal/storage/containers"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
)

const (
	tcpProtocol = "tcp"
	httpScheme  = "http://"
	hostName    = "localhost"

	defaultReplicationFactor = 1
)

type instanceRef struct {
	name           string
	environment    string
	remoteHost     string
	publishedHost  string
	runtime        container_runtime.ContainerRuntime
	instance       container.Summary
	webUi          *container.Summary
	boundServiceId int64
}

func (r instanceRef) isOnboarded() bool {
	return r.boundServiceId != 0 || r.instance.Labels[labels.OnboardedFromLabel] != ""
}

// isWebUiSidecar tells the sidecar layout (web ui shares the garage
// container's network namespace, so garage publishes the web ui port) from
// the legacy layout (web ui is a separate service publishing its own port).
func (r instanceRef) isWebUiSidecar() bool {
	if r.webUi == nil {
		return false
	}

	_, isSidecar := r.webUi.Labels[labels.Sidecar]

	return isSidecar
}

func (r instanceRef) webUiPortSource() container.Summary {
	if r.isWebUiSidecar() {
		return r.instance
	}

	return *r.webUi
}

// webUiHostName is the docker network name the web ui answers on: a sidecar
// is reached through its garage container, a legacy web ui through itself.
func (r instanceRef) webUiHostName() string {
	if r.isWebUiSidecar() {
		return domain.S3ServiceName(r.name)
	}

	return domain.S3WebUiServiceName(r.name)
}

func (s *S3ServiceImpl) discoverInstances(ctx context.Context) ([]instanceRef, error) {
	environments, err := s.dataStorage.Environments().ListEnvironments(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing environments")
	}

	refs := make([]instanceRef, 0)

	for _, environment := range environments {
		found, discoverErr := s.discoverInEnvironment(ctx, environment)
		if discoverErr != nil {
			return nil, rerrors.Wrap(discoverErr)
		}

		refs = append(refs, found...)
	}

	return refs, nil
}

func (s *S3ServiceImpl) discoverInEnvironment(
	ctx context.Context,
	environment domain.Environment,
) ([]instanceRef, error) {
	runtime, err := s.runtimes.Runtime(ctx, environment.Name)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving container runtime")
	}

	listReq := &velez_api.ListSmerds_Request{Environment: environment.Name}

	list, err := runtime.ListContainers(ctx, listReq)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing containers")
	}

	webUis := make(map[string]container.Summary)

	for _, summary := range list {
		name, isWebUi := summary.Labels[labels.S3WebUiLabel]
		if isWebUi {
			webUis[name] = summary
		}
	}

	refs := make([]instanceRef, 0)

	for _, summary := range list {
		name, isInstance := summary.Labels[labels.S3InstanceLabel]
		if !isInstance {
			continue
		}

		ref := instanceRef{
			name:          name,
			environment:   environment.Name,
			remoteHost:    environment.RemoteHost(s.docker.Host()),
			publishedHost: environment.PublishedHost(s.docker.Host()),
			runtime:       runtime,
			instance:      summary,
		}

		webUi, hasWebUi := webUis[name]
		if hasWebUi {
			ref.webUi = &webUi
		}

		refs = append(refs, ref)
	}

	bound, err := s.discoverBoundInstances(ctx, runtime, environment)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return append(refs, bound...), nil
}

func (s *S3ServiceImpl) discoverBoundInstances(
	ctx context.Context, runtime container_runtime.ContainerRuntime, environment domain.Environment,
) ([]instanceRef, error) {
	containersStorage := s.dataStorage.Containers()
	if containersStorage == nil {
		return nil, nil
	}

	rows, err := containersStorage.ListByNode(ctx, domain.SelfNodeId, environment.Name)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing Garage containers")
	}

	byContainer := make(map[string]containers_queries.ListContainersByNodeEnvironmentRow)

	for _, row := range rows {
		if !row.ServiceName.Valid || !row.ServiceID.Valid {
			continue
		}

		name, hasPrefix := strings.CutPrefix(row.ServiceName.String, labels.S3NamePrefix)
		if !hasPrefix || name == "" {
			continue
		}

		request, specErr := observed.Specification(row)
		if specErr != nil {
			return nil, rerrors.Wrap(specErr)
		}

		if request == nil || request.GetLabels()[labels.Sidecar] != "" {
			continue
		}

		// The admin credential is written atomically with Garage's binding.
		// A generic registration can also use an s3_ service name.
		_, err = s.secretsStore.Get(ctx, domain.S3AdminTokenSecretRef(name))
		if rerrors.Is(err, user_errors.ErrSecretNotFound) {
			continue
		}

		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		byContainer[row.Name] = row
	}

	if len(byContainer) == 0 {
		return nil, nil
	}

	containers, err := runtime.ListAllContainers(ctx, 0)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	refs := make([]instanceRef, 0, len(byContainer))

	for _, summary := range containers {
		if len(summary.Names) == 0 || !domain.IsGarageImage(summary.Image) || summary.Labels[labels.S3InstanceLabel] != "" {
			continue
		}

		row, found := byContainer[strings.TrimPrefix(summary.Names[0], "/")]
		if !found {
			continue
		}

		ref := instanceRef{
			name:           strings.TrimPrefix(row.ServiceName.String, labels.S3NamePrefix),
			environment:    environment.Name,
			remoteHost:     environment.RemoteHost(s.docker.Host()),
			publishedHost:  environment.PublishedHost(s.docker.Host()),
			runtime:        runtime,
			instance:       summary,
			boundServiceId: row.ServiceID.Int64,
		}

		refs = append(refs, ref)
	}

	return refs, nil
}

func (s *S3ServiceImpl) findInstance(ctx context.Context, name string) (instanceRef, error) {
	refs, err := s.discoverInstances(ctx)
	if err != nil {
		return instanceRef{}, rerrors.Wrap(err)
	}

	for _, ref := range refs {
		if ref.name == name {
			return ref, nil
		}
	}

	return instanceRef{}, rerrors.Wrap(user_errors.ErrS3InstanceNotFound)
}

func (s *S3ServiceImpl) connect(ctx context.Context, name string) (instanceRef, *garage.Client, error) {
	ref, err := s.findInstance(ctx, name)
	if err != nil {
		return instanceRef{}, nil, rerrors.Wrap(err)
	}

	adminToken, err := s.secretsStore.Get(ctx, domain.S3AdminTokenSecretRef(name))
	if err != nil {
		return instanceRef{}, nil, rerrors.Wrap(err, "error getting garage admin token")
	}

	adminUrl, err := ref.adminUrl(ctx)
	if err != nil {
		return instanceRef{}, nil, rerrors.Wrap(err, "error resolving garage admin url")
	}

	return ref, garage.New(adminUrl, adminToken), nil
}

func (r instanceRef) adminUrl(ctx context.Context) (string, error) {
	if !r.isOnboarded() {
		url, err := garage.AdminUrl(ctx, r.runtime, domain.S3ServiceName(r.name))
		if err != nil {
			return "", rerrors.Wrap(err)
		}

		return url, nil
	}

	info, found, err := r.runtime.InspectAny(ctx, r.instance.ID)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	if !found {
		return "", rerrors.Wrap(user_errors.ErrS3InstanceNotFound)
	}

	url, err := garage.AdminUrlFromInspect(r.runtime, info)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	return url, nil
}

func (s *S3ServiceImpl) instanceConfig(ctx context.Context, ref instanceRef) ([]byte, error) {
	if !ref.isOnboarded() {
		content, err := s.configResolver.ReadFile(ctx, domain.S3ServiceName(ref.name), ref.environment, domain.S3ConfigPath)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}

		return content, nil
	}

	info, found, err := ref.runtime.InspectAny(ctx, ref.instance.ID)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	if !found || info.Config == nil {
		return nil, rerrors.Wrap(user_errors.ErrS3InstanceNotFound)
	}

	file := domain.GarageConfigPath(info.Args, parser.ToDockerEnv(info.Config.Env))

	content, err := container_runtime.ReadInspectedContainerFile(ctx, ref.runtime, info.ID, file)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return content, nil
}

func (r instanceRef) endpoints(ctx context.Context) (external, internal string) {
	serviceName := domain.S3ServiceName(r.name)
	port := hostPort(r.instance, domain.S3ApiContainerPort)

	if !r.isOnboarded() {
		return s3Endpoint(serviceName, r.remoteHost, port), internalEndpoint(serviceName, domain.S3ApiContainerPort)
	}

	info, found, err := r.runtime.InspectAny(ctx, r.instance.ID)
	if err != nil || !found {
		return "", ""
	}

	if port != 0 {
		host := r.remoteHost
		if host == "" {
			host = hostName
		}

		external = publishedEndpoint(host, port)
	}

	address, err := r.runtime.ContainerAddress(info, domain.S3ApiContainerPort)
	if err == nil {
		internal = httpScheme + address
		if env.IsInContainer() || external == "" {
			external = internal
		}
	}

	return external, internal
}

func (s *S3ServiceImpl) describe(ctx context.Context, ref instanceRef) domain.S3Instance {
	instance := domain.S3Instance{
		Name:              ref.name,
		S3Port:            hostPort(ref.instance, domain.S3ApiContainerPort),
		Region:            domain.S3DefaultRegion,
		ReplicationFactor: defaultReplicationFactor,
		Environment:       ref.environment,
		RemoteHost:        ref.remoteHost,
		PublishedHost:     ref.publishedHost,
		Status:            ref.instance.State,
		CreatedAt:         time.Unix(ref.instance.Created, 0),
	}

	if ref.webUi != nil {
		instance.WebUiPort = hostPort(ref.webUiPortSource(), domain.S3WebUiContainerPort)
	}

	content, err := s.instanceConfig(ctx, ref)
	if err != nil {
		log.Ctx(ctx).Warn().
			Str("instance", ref.name).
			Err(err).
			Msg("error reading s3 instance config, falling back to defaults")

		return instance
	}

	region, replicationFactor := parseGarageConfig(content)

	if region != "" {
		instance.Region = region
	}

	if replicationFactor != 0 {
		instance.ReplicationFactor = replicationFactor
	}

	return instance
}

func hostPort(summary container.Summary, privatePort uint16) uint32 {
	for _, port := range summary.Ports {
		if port.PrivatePort == privatePort && port.Type == tcpProtocol && port.PublicPort != 0 {
			return uint32(port.PublicPort)
		}
	}

	return 0
}

// s3Endpoint takes the prefixed service name. It mirrors the jobs package's
// registryInstanceUrl: a Velez inside a container reaches the instance over
// the docker network, a bare binary only through the host-published port.
// An instance on a remote daemon is reachable by neither, only through the
// remote host's published port.
func s3Endpoint(serviceName, remoteHost string, publishedPort uint32) string {
	if publishedPort == 0 {
		return ""
	}

	if remoteHost != "" {
		return publishedEndpoint(remoteHost, publishedPort)
	}

	if env.IsInContainer() {
		return internalEndpoint(serviceName, domain.S3ApiContainerPort)
	}

	return publishedEndpoint(hostName, publishedPort)
}

func publishedEndpoint(host string, publishedPort uint32) string {
	return httpScheme + net.JoinHostPort(host, strconv.Itoa(int(publishedPort)))
}

func internalEndpoint(host string, port int) string {
	return httpScheme + net.JoinHostPort(host, strconv.Itoa(port))
}

func webUiEndpoint(webUiServiceName, publishedHost, remoteHost string, publishedPort uint32) string {
	if publishedHost != "" {
		return publishedEndpoint(publishedHost, publishedPort)
	}

	if remoteHost != "" {
		return publishedEndpoint(remoteHost, publishedPort)
	}

	if env.IsInContainer() {
		return internalEndpoint(webUiServiceName, domain.S3WebUiContainerPort)
	}

	return publishedEndpoint(hostName, publishedPort)
}
