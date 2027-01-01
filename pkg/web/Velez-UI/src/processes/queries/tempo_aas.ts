import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {CreateTempoInstanceRequest} from "@/app/api/velez/tempo_api.pb"
import {tempoAasService} from "@/processes/api/tempo_aas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const TEMPO_INSTANCES_QUERY_KEY = ["tempo-instances"]
const TEMPO_CREDENTIALS_KEY = ["tempo-credentials"]

export function useListTempoInstancesQuery() {
    return useQuery({
        queryKey: TEMPO_INSTANCES_QUERY_KEY,
        queryFn: () => tempoAasService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function useCreateTempoInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: CreateTempoInstanceRequest) => tempoAasService.createInstance(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: TEMPO_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useDropTempoInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => tempoAasService.dropInstance(name),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: TEMPO_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function useGetTempoInstanceCredentialsQuery(name: string, enabled = true) {
    return useQuery({
        queryKey: [...TEMPO_CREDENTIALS_KEY, name],
        queryFn: () => tempoAasService.credentials(name),
        enabled: Boolean(name) && enabled,
    })
}
