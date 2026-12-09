package verv_services

import (
	"context"
	"time"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
)

func (v *VervServicesServiceImpl) GetServiceMetrics(
	ctx context.Context,
	serviceName, environment string,
) (domain.ServiceMetrics, error) {
	req := &velez_api.ListSmerds_Request{
		Label:       map[string]string{labels.VervServiceLabel: serviceName},
		Environment: environment,
	}

	resp, err := v.containerService.ListSmerds(ctx, req)
	if err != nil {
		return domain.ServiceMetrics{}, rerrors.Wrap(err, "error listing smerds")
	}

	// single-mode fallback: find container by name when VERV_SERVICE label is absent
	if len(resp.GetSmerds()) == 0 {
		req = &velez_api.ListSmerds_Request{Name: &serviceName, Environment: environment}

		resp, err = v.containerService.ListSmerds(ctx, req)
		if err != nil {
			return domain.ServiceMetrics{}, rerrors.Wrap(err, "error listing smerds")
		}

		resp.Smerds = exactNameMatches(resp.GetSmerds(), serviceName)
	}

	runtime, err := v.runtimes.Runtime(ctx, environment)
	if err != nil {
		return domain.ServiceMetrics{}, rerrors.Wrap(err, "error resolving environment")
	}

	smerds := excludeSidecars(resp.GetSmerds())

	metrics := domain.ServiceMetrics{
		ReplicasDesired: uint32(len(smerds)),
	}

	if len(smerds) == 0 {
		return metrics, nil
	}

	var (
		totalCPU            float64
		maxMemUsage         uint64
		maxMemLimit         uint64
		replicasRunning     uint32
		earliestStartedTime *time.Time
	)

	for _, smerd := range smerds {
		if smerd.GetStatus() != velez_api.Smerd_running {
			continue
		}

		stats, err := runtime.Stats(ctx, smerd.GetName())
		if err != nil {
			continue
		}

		totalCPU += stats.CpuPercent
		if stats.MemUsageMi > maxMemUsage {
			maxMemUsage = stats.MemUsageMi
		}

		if stats.MemLimitMi > maxMemLimit {
			maxMemLimit = stats.MemLimitMi
		}

		replicasRunning++

		if earliestStartedTime == nil || stats.StartedAt.Before(*earliestStartedTime) {
			earliestStartedTime = &stats.StartedAt
		}
	}

	metrics.CpuPercent = totalCPU
	metrics.MemMi = maxMemUsage
	metrics.MemMaxMi = maxMemLimit
	metrics.ReplicasRunning = replicasRunning

	if earliestStartedTime != nil {
		metrics.UptimeSeconds = uint64(time.Since(*earliestStartedTime).Seconds())
	}

	return metrics, nil
}

// exactNameMatches keeps only the smerds whose name equals serviceName:
// Docker's name filter is an unanchored substring match, so a fallback lookup
// for "artel" also returns "haproxy_artel" and "pgaas_artel". Names returned
// by ListSmerds are already virtual (environment suffix stripped by
// ContainerRuntime.ListContainers), so a plain equality check is enough.
func exactNameMatches(smerds []*velez_api.Smerd, serviceName string) []*velez_api.Smerd {
	matched := make([]*velez_api.Smerd, 0, len(smerds))

	for _, smerd := range smerds {
		if smerd.GetName() == serviceName {
			matched = append(matched, smerd)
		}
	}

	return matched
}

// excludeSidecars drops sidecar containers (e.g. the VCN network-host
// sidecar): they carry the VERV_SERVICE label too, but they are not
// replicas of the service.
func excludeSidecars(smerds []*velez_api.Smerd) []*velez_api.Smerd {
	filtered := make([]*velez_api.Smerd, 0, len(smerds))

	for _, smerd := range smerds {
		_, isSidecar := smerd.GetLabels()[labels.Sidecar]
		if isSidecar {
			continue
		}

		filtered = append(filtered, smerd)
	}

	return filtered
}
