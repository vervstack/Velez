import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {CreateVictoriaMetricsInstanceRequest} from "@/app/api/velez/victoria_metrics_api.pb"
import {victoriaMetricsAasService} from "@/processes/api/victoria_metrics_aas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const VICTORIAMETRICS_INSTANCES_QUERY_KEY = ["victoriametrics-instances"]
const VICTORIAMETRICS_CREDENTIALS_KEY = ["victoriametrics-credentials"]

export function useListVictoriaMetricsInstancesQuery() {
    return useQuery({
        queryKey: VICTORIAMETRICS_INSTANCES_QUERY_KEY,
        queryFn: () => victoriaMetricsAasService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function useCreateVictoriaMetricsInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: CreateVictoriaMetricsInstanceRequest) => victoriaMetricsAasService.createInstance(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: VICTORIAMETRICS_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useDropVictoriaMetricsInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => victoriaMetricsAasService.dropInstance(name),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: VICTORIAMETRICS_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useGetVictoriaMetricsInstanceCredentialsQuery(name: string, enabled = true) {
    return useQuery({
        queryKey: [...VICTORIAMETRICS_CREDENTIALS_KEY, name],
        queryFn: () => victoriaMetricsAasService.credentials(name),
        enabled: Boolean(name) && enabled,
    })
}
