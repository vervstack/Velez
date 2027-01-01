import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {CreateGrafanaInstanceRequest} from "@/app/api/velez/grafana_api.pb"
import {grafanaAasService} from "@/processes/api/grafana_aas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const GRAFANA_INSTANCES_QUERY_KEY = ["grafana-instances"]
const GRAFANA_CREDENTIALS_KEY = ["grafana-credentials"]

export function useListGrafanaInstancesQuery() {
    return useQuery({
        queryKey: GRAFANA_INSTANCES_QUERY_KEY,
        queryFn: () => grafanaAasService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function useCreateGrafanaInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: CreateGrafanaInstanceRequest) => grafanaAasService.createInstance(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: GRAFANA_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useDropGrafanaInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => grafanaAasService.dropInstance(name),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: GRAFANA_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useGetGrafanaInstanceCredentialsQuery(name: string, enabled = true) {
    return useQuery({
        queryKey: [...GRAFANA_CREDENTIALS_KEY, name],
        queryFn: () => grafanaAasService.credentials(name),
        enabled: Boolean(name) && enabled,
    })
}
