package verv_services

import (
	"context"
	"slices"
	"strings"

	"github.com/rs/zerolog/log"
	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/proxyenv"
	"go.vervstack.ru/Velez/internal/service/dms"
	"go.vervstack.ru/Velez/internal/service/service_manager/webserveraas"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

func (v *VervServicesServiceImpl) Get(ctx context.Context, r domain.GetServiceReq) (domain.Service, error) {
	if r.Name == "" {
		return domain.Service{}, rerrors.Wrap(user_errors.ErrServiceNameRequiredToFind)
	}

	service, err := v.dataStorage.Services().GetByName(ctx, r.Name)
	if err != nil {
		return domain.Service{}, rerrors.Wrap(err, "error getting service by name from storage")
	}

	// GetByName backends don't all populate Labels. Derive the prefix-based
	// classification here as a fallback; enrichServiceAbout refines it from
	// the container's AAS marker labels once a smerd is found. Resource-type
	// classification is intentionally skipped on this path.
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

	if classLabels := classifySmerdLabels(svc.Name, lbl); len(classLabels) > 0 {
		svc.Labels = classLabels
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
func classifySmerdLabels(serviceName string, lbl map[string]string) []string {
	switch {
	case lbl[labels.WebServerInstanceLabel] == serviceName:
		return []string{domain.LabelServiceWebServer}
	case lbl[labels.DindInstanceLabel] != "":
		return []string{domain.LabelServiceDind}
	case lbl[labels.PgaasInstanceLabel] != "":
		return []string{domain.LabelServicePgaas}
	case lbl[labels.S3InstanceLabel] != "":
		return []string{domain.LabelServiceS3}
	case lbl[labels.CouchdbInstanceLabel] != "":
		return []string{domain.LabelServiceCouchdb}
	case lbl[labels.RedisInstanceLabel] != "" || lbl[labels.RedisSentinelLabel] != "":
		return []string{domain.LabelServiceRedis}
	case lbl[labels.ClickhouseInstanceLabel] != "":
		return []string{domain.LabelServiceClickhouse}
	case lbl[labels.KafkaInstanceLabel] != "":
		return []string{domain.LabelServiceKafka}
	case lbl[labels.GrafanaInstanceLabel] != "":
		return []string{domain.LabelServiceGrafana}
	case lbl[labels.LokiInstanceLabel] != "":
		return []string{domain.LabelServiceLoki}
	case lbl[labels.VictoriaMetricsInstanceLabel] != "":
		return []string{domain.LabelServiceVictoriaMetrics}
	case lbl[labels.TempoInstanceLabel] != "":
		return []string{domain.LabelServiceTempo}
	case lbl[labels.RegistryaasInstanceLabel] != "":
		return []string{domain.LabelServiceRegistry}
	case lbl[labels.HaproxyInstanceLabel] != "":
		return []string{domain.LabelServiceHaproxy}
	case lbl[labels.RunnerInstanceLabel] != "":
		provider := strings.ToUpper(lbl[labels.RunnerProviderLabel])
		if strings.Contains(provider, "GITLAB") {
			return []string{domain.LabelServiceRunnerGitlab}
		}

		if strings.Contains(provider, "GITHUB") {
			return []string{domain.LabelServiceRunnerGithub}
		}
	}

	return nil
}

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

func (v *VervServicesServiceImpl) findServiceSmerd(
	ctx context.Context, name string,
) (*velez_api.Smerd, string, error) {
	req := &velez_api.ListSmerds_Request{Label: map[string]string{labels.VervServiceLabel: name}}

	resp, err := v.containerService.ListSmerds(ctx, req)
	if err != nil {
		return nil, "", rerrors.Wrap(err)
	}

	for _, smerd := range resp.GetSmerds() {
		if smerd.GetLabels()[labels.RedisSentinelLabel] == "" {
			return smerd, "", nil
		}
	}

	if len(resp.GetSmerds()) > 0 {
		return resp.GetSmerds()[0], "", nil
	}

	return nil, "", nil
}
