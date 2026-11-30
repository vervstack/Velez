package webserveraas

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/clients/node_clients/container_runtime"
	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/parser"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

type instanceRef struct {
	name        string
	environment string
	summary     container.Summary
	runtime     container_runtime.ContainerRuntime
}

func (s *Service) GetInstance(ctx context.Context, name string) (domain.WebServer, error) {
	if name == "" {
		return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	refs, err := s.discover(ctx, name)
	if err != nil {
		return domain.WebServer{}, rerrors.Wrap(err)
	}

	for _, ref := range refs {
		return ref.describe(ctx)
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

	return refs, nil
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

		ref := instanceRef{name: instanceName, environment: environment, summary: summary, runtime: runtime}

		refs = append(refs, ref)
	}

	return refs, nil
}

func (r instanceRef) describe(ctx context.Context) (domain.WebServer, error) {
	info, found, err := r.runtime.Inspect(ctx, r.summary.ID)
	if err != nil {
		return domain.WebServer{}, rerrors.Wrap(err, "error inspecting WebServer container")
	}

	if !found {
		return domain.WebServer{}, rerrors.Wrap(user_errors.ErrWebServerNotFound)
	}

	instance := domain.WebServer{
		Name:        r.name,
		Image:       r.summary.Image,
		Status:      r.summary.State,
		CreatedAt:   time.Unix(r.summary.Created, 0),
		Environment: r.environment,
	}

	if info.Config != nil {
		instance.Image = info.Config.Image
	}

	if info.HostConfig != nil {
		for _, port := range parser.ToPortsFromInspect(info) {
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
