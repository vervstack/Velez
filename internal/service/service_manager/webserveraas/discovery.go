package webserveraas

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage"
	observed "go.vervstack.ru/Velez/internal/storage/containers"
	"go.vervstack.ru/Velez/internal/storage/postgres/generated/containers_queries"
)

type instanceRef struct {
	name         string
	environment  string
	containerRef string
	isAdopted    bool
	isPending    bool
	isBound      bool
	runtime      container_runtime.ContainerRuntime
}

func (s *Service) GetInstance(ctx context.Context, name string) (domain.WebServer, error) {
	if name == "" {
		return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	refs, err := s.discover(ctx, name)
	if err != nil {
		return domain.WebServer{}, rerrors.Wrap(err)
	}

	return describeFirst(ctx, refs)
}

func describeFirst(ctx context.Context, refs []instanceRef) (domain.WebServer, error) {
	for _, ref := range refs {
		instance, err := ref.describe(ctx)
		if rerrors.Is(err, user_errors.ErrWebServerNotFound) {
			continue
		}

		if err != nil {
			return domain.WebServer{}, rerrors.Wrap(err)
		}

		return instance, nil
	}

	return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
}

func (s *Service) ListInstances(ctx context.Context, paging domain.Paging) ([]domain.WebServer, uint64, error) {
	refs, err := s.discover(ctx, "")
	if err != nil {
		return nil, 0, rerrors.Wrap(err)
	}

	slices.SortFunc(refs, func(a, b instanceRef) int { return strings.Compare(a.name, b.name) })

	total := uint64(len(refs))
	if paging.Offset >= total {
		return nil, total, nil
	}

	refs = refs[paging.Offset:]
	if paging.Limit > 0 && paging.Limit < uint64(len(refs)) {
		refs = refs[:paging.Limit]
	}

	instances := make([]domain.WebServer, 0, len(refs))
	for _, ref := range refs {
		instance, describeErr := ref.describe(ctx)
		if rerrors.Is(describeErr, user_errors.ErrWebServerNotFound) {
			continue
		}

		if describeErr != nil {
			return nil, 0, rerrors.Wrap(describeErr)
		}

		instances = append(instances, instance)
	}

	return instances, total, nil
}

func (s *Service) discover(ctx context.Context, name string) ([]instanceRef, error) {
	environments, err := s.dataStorage.Environments().ListEnvironments(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServer environments")
	}

	var refs []instanceRef

	for _, environment := range environments {
		found, discoverErr := s.discoverInEnvironment(ctx, environment.Name, name)
		if discoverErr != nil {
			return nil, rerrors.Wrap(discoverErr)
		}

		refs = append(refs, found...)
	}

	pending, err := s.pendingRefs(ctx, name)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return append(refs, pending...), nil
}

func (s *Service) discoverInEnvironment(ctx context.Context, environment, name string) ([]instanceRef, error) {
	runtime, err := s.runtimes.Runtime(ctx, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error resolving WebServer runtime")
	}

	req := &velez_api.ListSmerds_Request{
		Label: map[string]string{labels.VervServiceLabel: name},
	}
	if name == "" {
		req.Label = nil
	}

	summaries, err := runtime.ListContainers(ctx, req)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServer containers")
	}

	var refs []instanceRef

	for _, summary := range summaries {
		instanceName := summary.Labels[labels.WebServerInstanceLabel]
		if instanceName == "" || summary.Labels[labels.VervServiceLabel] != instanceName {
			continue
		}

		if name != "" && instanceName != name {
			continue
		}

		ref := instanceRef{
			name: instanceName, environment: environment, containerRef: summary.ID, runtime: runtime,
			isAdopted: summary.Labels[labels.WebServerOriginalIdLabel] != "",
		}

		refs = append(refs, ref)
	}

	if s.dataStorage.IsStatefull() {
		bound, boundErr := s.boundRefs(ctx, environment, name, runtime)
		if boundErr != nil {
			return nil, rerrors.Wrap(boundErr)
		}

		refs = append(refs, bound...)
	}

	return refs, nil
}

func (s *Service) boundRefs(
	ctx context.Context, environment, name string, runtime container_runtime.ContainerRuntime,
) ([]instanceRef, error) {
	bindings, err := s.dataStorage.Containers().ListByNode(ctx, domain.SelfNodeId, environment)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing WebServer bindings")
	}

	var refs []instanceRef

	for _, binding := range bindings {
		if !binding.ServiceName.Valid || (name != "" && name != binding.ServiceName.String) {
			continue
		}

		isWebServer, specErr := s.isWebServerBinding(ctx, binding)
		if specErr != nil {
			return nil, rerrors.Wrap(specErr)
		}

		if isWebServer {
			refs = append(refs, instanceRef{
				name: binding.ServiceName.String, environment: environment, containerRef: binding.Name,
				runtime: runtime, isAdopted: true, isBound: true,
			})
		}
	}

	return refs, nil
}

func (s *Service) isWebServerBinding(
	_ context.Context, binding containers_queries.ListContainersByNodeEnvironmentRow,
) (bool, error) {
	request, err := observed.Specification(binding)
	if err != nil {
		return false, rerrors.Wrap(err)
	}

	if request == nil || request.GetLabels()[labels.Sidecar] != "" {
		return false, nil
	}

	return request.GetLabels()[labels.WebServerInstanceLabel] == binding.ServiceName.String, nil
}

func (r instanceRef) describe(ctx context.Context) (domain.WebServer, error) {
	info, found, err := r.runtime.InspectAny(ctx, r.containerRef)
	if err != nil {
		return domain.WebServer{}, rerrors.Wrap(err, "error inspecting WebServer container")
	}

	if !found {
		return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	createdAt, _ := time.Parse(time.RFC3339Nano, info.Created)
	instance := domain.WebServer{
		Name: r.name, CreatedAt: createdAt, Environment: r.environment,
		ContainerId: info.ID, IsAdopted: r.isAdopted, IsAdoptionPending: r.isPending, IsBound: r.isBound,
	}

	if info.State != nil {
		instance.Status = info.State.Status
	}

	if info.Config != nil {
		instance.Image = info.Config.Image
	}

	if info.HostConfig != nil {
		for _, port := range parser.ToPortsFromInspect(info) {
			if port.GetProtocol() != velez_api.Port_tcp {
				continue
			}

			switch port.GetServicePortNumber() {
			case domain.WebServerHTTPPort:
				instance.HTTPPort = port.GetExposedTo()
			case domain.WebServerHTTPSPort:
				instance.HTTPSPort = port.GetExposedTo()
			}
		}
	}

	return instance, nil
}

// GetBoundInstance looks up a WebServer registered by a cluster container binding.
func GetBoundInstance(
	ctx context.Context, dataStorage storage.Storage, runtimes container_runtime.RuntimeResolver, name string,
) (domain.WebServer, error) {
	if !dataStorage.IsStatefull() {
		return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	envs, err := dataStorage.Environments().ListEnvironments(ctx)
	if err != nil {
		return domain.WebServer{}, rerrors.Wrap(err)
	}

	svc := &Service{dataStorage: dataStorage}

	for _, environment := range envs {
		runtime, runtimeErr := runtimes.Runtime(ctx, environment.Name)
		if runtimeErr != nil {
			return domain.WebServer{}, rerrors.Wrap(runtimeErr)
		}

		refs, refsErr := svc.boundRefs(ctx, environment.Name, name, runtime)
		if refsErr != nil {
			return domain.WebServer{}, rerrors.Wrap(refsErr)
		}

		instance, describeErr := describeFirst(ctx, refs)
		if rerrors.Is(describeErr, user_errors.ErrWebServerNotFound) {
			continue
		}

		if describeErr != nil {
			return domain.WebServer{}, rerrors.Wrap(describeErr)
		}

		return instance, nil
	}

	return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
}
