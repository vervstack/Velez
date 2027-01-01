import {useMutation, useQuery} from "@tanstack/react-query"

import type {
    GetServiceObservabilityResponse,
    SetPostgresMetricsExporterRequest,
} from "@/app/api/velez/observability_api.pb"
import {ObservabilitySignalState} from "@/app/api/velez/observability_api.pb"
import {postgresMetricsExporterService} from "@/processes/api/pg_metrics_exporter.ts"

export const SERVICE_OBSERVABILITY_QUERY_KEY = ["service-observability"]

export function isPostgresExporterEnabled(response?: GetServiceObservabilityResponse): boolean {
    const obs = response?.observability
    return Boolean(obs?.metricsPort) ||
        obs?.metrics?.state === ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED
}

export function useGetServiceObservabilityQuery(serviceKey: string, enabled = true) {
    return useQuery({
        queryKey: [...SERVICE_OBSERVABILITY_QUERY_KEY, serviceKey],
        queryFn: () => postgresMetricsExporterService.serviceObservability(serviceKey),
        enabled: Boolean(serviceKey) && enabled,
    })
}

export function useSetPostgresMetricsExporterMutation() {
    return useMutation({
        mutationFn: (req: SetPostgresMetricsExporterRequest) =>
            postgresMetricsExporterService.setPostgresMetricsExporter(req),
    })
}
