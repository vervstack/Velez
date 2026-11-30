package verv_services

import (
	"context"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/service/service_manager/webserveraas"
)

func (v *VervServicesServiceImpl) List(ctx context.Context, req domain.ListServicesReq) (domain.ServiceList, error) {
	list, err := v.dataStorage.Services().List(ctx, req)
	if err != nil {
		return domain.ServiceList{}, rerrors.Wrap(err, "error listing services")
	}

	// Enrich services with smerd data (best-effort)
	for i := range list.Services {
		_ = v.enrichServiceWithSmerdData(ctx, &list.Services[i])

		markOwnEntryRunning(&list.Services[i])
	}

	return list, nil
}

// Velez's own container is never registered as a Velez-managed smerd, so
// enrichment leaves its status empty; the process answering this call is alive.
func markOwnEntryRunning(svc *domain.ServiceBaseInfo) {
	if svc.Name == domain.VelezServiceName && svc.Status == "" {
		svc.Status = StatusRunning
	}
}

func (v *VervServicesServiceImpl) enrichServiceWithSmerdData(ctx context.Context, svc *domain.ServiceBaseInfo) error {
	latestSmerd, _, err := v.findServiceSmerd(ctx, svc.Name)
	if err != nil {
		return rerrors.Wrap(err, "error listing smerds for service")
	}

	if latestSmerd == nil {
		instance, boundErr := webserveraas.GetBoundInstance(ctx, v.dataStorage, v.runtimes, svc.Name)
		if boundErr == nil {
			svc.Labels = []string{domain.LabelServiceWebServer}
			svc.Status = instance.Status
			svc.ImageName = instance.Image
		}

		return nil
	}

	svc.ImageName = latestSmerd.GetImageName()
	if latestSmerd.GetLabels()[labels.WebServerInstanceLabel] == svc.Name {
		svc.Labels = []string{domain.LabelServiceWebServer}
	}

	// Map smerd status to service status (best-effort mapping)
	svc.Status = mapSmerdStatus(latestSmerd.GetStatus())

	// Extract 'env' label if it exists
	if latestSmerd.Labels != nil {
		if envVal, ok := latestSmerd.GetLabels()["env"]; ok {
			svc.Env = envVal
		}

		svc.Repo = latestSmerd.GetLabels()[labels.RepoLabel]
	}

	return nil
}

func mapSmerdStatus(smerdStatus velez_api.Smerd_Status) string {
	switch smerdStatus {
	case velez_api.Smerd_running:
		return StatusRunning
	case velez_api.Smerd_paused:
		return StatusDegraded
	case velez_api.Smerd_exited, velez_api.Smerd_dead:
		return StatusStopped
	case velez_api.Smerd_unknown, velez_api.Smerd_created, velez_api.Smerd_restarting, velez_api.Smerd_removing:
		return ""
	}

	return ""
}
