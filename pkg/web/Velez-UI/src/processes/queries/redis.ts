import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    AddRedisNodeRequest,
    CreateRedisInstanceRequest,
} from "@/app/api/velez/redis_api.pb"
import {redisService} from "@/processes/api/redisaas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const REDIS_INSTANCES_QUERY_KEY = ["redis-instances"]
function redisCredentialsKey(name: string) {
    return ["redis-credentials", name]
}
function redisTopologyKey(name: string) {
    return ["redis-topology", name]
}

export function useListRedisInstancesQuery() {
    return useQuery({
        queryKey: REDIS_INSTANCES_QUERY_KEY,
        queryFn: () => redisService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function CreateRedisInstanceMutation() {
    return useMutation({mutationFn: (req: CreateRedisInstanceRequest) => redisService.createInstance(req)})
}

export function DropRedisInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => redisService.dropInstance(name),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: REDIS_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function AddRedisNodeMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: AddRedisNodeRequest) => redisService.addNode(req),
        onSuccess: () => {
            void client.invalidateQueries({queryKey: REDIS_INSTANCES_QUERY_KEY})
            void client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function GetRedisInstanceCredentialsQuery(name: string) {
    return useQuery({
        queryKey: redisCredentialsKey(name),
        queryFn: () => redisService.credentials(name),
        enabled: false,
    })
}

export function useGetRedisTopologyQuery(name: string, enabled = true) {
    return useQuery({
        queryKey: redisTopologyKey(name),
        queryFn: () => redisService.topology(name),
        enabled: Boolean(name) && enabled,
        refetchInterval: 15000,
    })
}
