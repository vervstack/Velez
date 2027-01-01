import {useContext} from "react"
import {QueryClient, QueryClientContext, useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    CreateGrafanaInstanceRequest,
    UpdateObservabilityConfigRequest,
    UpdateServiceObservabilityRequest,
} from "@/processes/api/observability.ts"
import {observabilityService} from "@/processes/api/observability.ts"

export const OBSERVABILITY_CONFIG_QUERY_KEY = ["observability-config"]
export const SERVICE_OBSERVABILITY_QUERY_KEY = ["service-observability"]
export const VELEZ_GRAFANA_OPTIONS_KEY = ["velez-grafana-options"]
export const VELEZ_LOKI_OPTIONS_KEY = ["velez-loki-options"]
export const VELEZ_VM_OPTIONS_KEY = ["velez-victoriametrics-options"]
export const VELEZ_TEMPO_OPTIONS_KEY = ["velez-tempo-options"]
export const PLUGINS_QUERY_KEY = ["plugins"]

export function serviceObservabilityKey(serviceName: string) {
    return [...SERVICE_OBSERVABILITY_QUERY_KEY, serviceName] as const
}

export function useObservabilityConfigQuery(enabled = true) {
    return useQuery({
        queryKey: OBSERVABILITY_CONFIG_QUERY_KEY,
        queryFn: () => observabilityService.getConfig(),
        enabled,
        staleTime: 10_000,
    })
}

const standaloneFallbackQueryClient = new QueryClient({
    defaultOptions: {queries: {retry: false, refetchOnWindowFocus: false}},
})

export function useServiceObservabilityQuery(serviceName: string | undefined, enabled = true) {
    const contextClient = useContext(QueryClientContext)
    return useQuery({
        queryKey: serviceObservabilityKey(serviceName ?? ""),
        queryFn: () => observabilityService.getServiceObservability(serviceName ?? ""),
        enabled: Boolean(serviceName) && enabled && contextClient !== undefined,
        staleTime: 10_000,
        refetchInterval: 15_000,
    }, contextClient ?? standaloneFallbackQueryClient)
}

export function useVelezGrafanaInstancesQuery(enabled = true) {
    return useQuery({
        queryKey: VELEZ_GRAFANA_OPTIONS_KEY,
        queryFn: () => observabilityService.listGrafanaInstances(),
        enabled,
        staleTime: 10_000,
    })
}

export function useVelezLokiInstancesQuery(enabled = true) {
    return useQuery({
        queryKey: VELEZ_LOKI_OPTIONS_KEY,
        queryFn: () => observabilityService.listLokiInstances(),
        enabled,
        staleTime: 10_000,
    })
}

export function useVelezVictoriaMetricsInstancesQuery(enabled = true) {
    return useQuery({
        queryKey: VELEZ_VM_OPTIONS_KEY,
        queryFn: () => observabilityService.listVictoriaMetricsInstances(),
        enabled,
        staleTime: 10_000,
    })
}

export function useVelezTempoInstancesQuery(enabled = true) {
    return useQuery({
        queryKey: VELEZ_TEMPO_OPTIONS_KEY,
        queryFn: () => observabilityService.listTempoInstances(),
        enabled,
        staleTime: 10_000,
    })
}

export function UpdateObservabilityConfigMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: UpdateObservabilityConfigRequest) => observabilityService.updateConfig(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: OBSERVABILITY_CONFIG_QUERY_KEY})
            void client.invalidateQueries({queryKey: PLUGINS_QUERY_KEY})
            void client.invalidateQueries({queryKey: SERVICE_OBSERVABILITY_QUERY_KEY})
        },
    })
}

export function UpdateServiceObservabilityMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: UpdateServiceObservabilityRequest) => observabilityService.updateServiceObservability(req),
        onSuccess: (_data, req) => {
            void client.invalidateQueries({queryKey: OBSERVABILITY_CONFIG_QUERY_KEY})
            void client.invalidateQueries({queryKey: SERVICE_OBSERVABILITY_QUERY_KEY})
            if (req.serviceKey) {
                void client.invalidateQueries({queryKey: serviceObservabilityKey(req.serviceKey)})
            }
        },
    })
}

export function DeployGrafanaStackMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: CreateGrafanaInstanceRequest) => observabilityService.createGrafanaInstance(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: VELEZ_GRAFANA_OPTIONS_KEY})
            void client.invalidateQueries({queryKey: PLUGINS_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}
