package verv_services

import (
	"context"
	"slices"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/proxyenv"
	"go.vervstack.ru/Velez/internal/service/dms"
	"go.vervstack.ru/Velez/internal/service/service_manager/webserveraas"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
)

func (v *VervServicesServiceImpl) Get(ctx context.Context, r domain.GetServiceReq) (domain.Service, error) {
	if r.Name == "" {
		return domain.Service{}, rerrors.Wrap(user_errors.ErrServiceNameRequiredToFind)
	}

	service, err := v.dataStorage.Services().GetByName(ctx, r.Name)
	if err != nil {
		return domain.Service{}, rerrors.Wrap(err, "error getting service by name from storage")
	}

	// GetByName backends don't all populate Labels (only the single-node
	// synthetic-velez path does). Derive the core/app classification here so
	// the detail response carries the same labels the service list shows.
	// Resource-type classification is intentionally not done here - it needs
	// the resource-name lookup the list path has, and the detail page only
	// branches on "service-core".
	if len(service.Labels) == 0 {
		service.Labels = domain.ClassifyService(service.Name, "", false)
	}

	err = v.enrichServiceAbout(ctx, &service)
	if err != nil {
		// best-effort; container may not exist yet
	}

	sidecars, err := v.listSidecars(ctx, service.Name)
	if err != nil {
		log.Ctx(ctx).Warn().
			Str("service", service.Name).
			Err(err).
			Msg("error listing service sidecars")
	}

	service.Sidecars = sidecars

	return service, nil
}

func (v *VervServicesServiceImpl) enrichServiceAbout(ctx context.Context, svc *domain.Service) error {
	smerd, environment, err := v.findServiceSmerd(ctx, svc.Name)
	if err != nil {
		return rerrors.Wrap(err, "error listing smerds for about")
	}

	if smerd == nil {
		if dms.HasInstance(ctx, v.dataStorage.Vervonomicons(), svc.Name) {
			svc.Labels = []string{domain.LabelServiceDms}
			svc.About = domain.AboutService{OriginalName: svc.Name, ServiceType: "DMS"}

			return nil
		}

		instance, boundErr := webserveraas.GetBoundInstance(ctx, v.dataStorage, v.runtimes, svc.Name)
		if boundErr == nil {
			svc.Labels = []string{domain.LabelServiceWebServer}
			svc.About = domain.AboutService{OriginalName: instance.Name, ServiceType: "WebServer"}
		}

		return nil
	}

	err = v.enrichServiceProxy(ctx, svc, environment, smerd.GetUuid())
	if err != nil {
		log.Ctx(ctx).Warn().
			Str("service", svc.Name).
			Err(err).
			Msg("error reading service proxy")
	}

	lbl := smerd.GetLabels()
	if lbl == nil {
		return nil
	}

	if lbl[labels.WebServerInstanceLabel] == svc.Name {
		svc.Labels = []string{domain.LabelServiceWebServer}
	}

	svc.About = domain.AboutService{
		OriginalName: lbl[labels.DisplayNameLabel],
		Description:  lbl[labels.DescriptionLabel],
		Env:          lbl[labels.EnvLabel],
		ServiceType:  lbl[labels.ServiceTypeLabel],
		Team:         lbl[labels.TeamLabel],
		Repo:         lbl[labels.RepoLabel],
		Port:         lbl[labels.PortLabel],
	}

	return nil
}

// enrichServiceProxy reads the proxy from the container's env: a container
// listing carries no env, only an inspect does.
func (v *VervServicesServiceImpl) enrichServiceProxy(
	ctx context.Context, svc *domain.Service, environment, containerId string,
) error {
	smerd, err := v.containerService.InspectSmerd(ctx, environment, containerId)
	if err != nil {
		return rerrors.Wrap(err, "error inspecting container for proxy")
	}

	svc.ProxyUrl, svc.ProxyBypassHosts = proxyenv.Parse(smerd.GetEnv())
	svc.ProxyBypassHosts = withoutDindHost(svc.ProxyBypassHosts, smerd.GetLabels()[labels.RunnerDindLabel])

	return nil
}

func withoutDindHost(hosts []string, dindName string) []string {
	if dindName == "" {
		return hosts
	}

	return slices.DeleteFunc(hosts, func(host string) bool {
		return host == dindName
	})
}

// findServiceSmerd preserves the default environment lookup. WebServers can
// also be deployed to another environment, so look for that exact service
// there when the default environment has no container.
func (v *VervServicesServiceImpl) findServiceSmerd(
	ctx context.Context, name string,
) (*velez_api.Smerd, string, error) {
	req := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: name}}

	resp, err := v.containerService.ListSmerds(ctx, req)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	if len(resp.GetSmerds()) > 0 {
		return resp.GetSmerds()[0], "", nil
	}

	if !v.dataStorage.IsStatefull() {
		return nil, "", nil
	}

	envs, err := v.environments().ListEnvironments(ctx)
	if err != nil {
		return nil, "", rerrors.Wrap(err, "error listing environments")
	}

	req.Label[labels.WebServerInstanceLabel] = name

	for _, environment := range envs {
		if environment.Name == environments.DefaultEnvironmentName {
			continue
		}

		req.Environment = environment.Name

		resp, err = v.containerService.ListSmerds(ctx, req)
		if err != nil {
			continue
		}

		if len(resp.GetSmerds()) > 0 {
			return resp.GetSmerds()[0], environment.Name, nil
		}
	}

	return nil, "", nil
}
