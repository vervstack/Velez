import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {CreateLokiInstanceRequest} from "@/app/api/velez/loki_api.pb"
import {lokiAasService} from "@/processes/api/loki_aas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const LOKI_INSTANCES_QUERY_KEY = ["loki-instances"]
const LOKI_CREDENTIALS_KEY = ["loki-credentials"]

export function useListLokiInstancesQuery() {
    return useQuery({
        queryKey: LOKI_INSTANCES_QUERY_KEY,
        queryFn: () => lokiAasService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function useCreateLokiInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: CreateLokiInstanceRequest) => lokiAasService.createInstance(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: LOKI_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useDropLokiInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => lokiAasService.dropInstance(name),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: LOKI_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useGetLokiInstanceCredentialsQuery(name: string, enabled = true) {
    return useQuery({
        queryKey: [...LOKI_CREDENTIALS_KEY, name],
        queryFn: () => lokiAasService.credentials(name),
        enabled: Boolean(name) && enabled,
    })
}
