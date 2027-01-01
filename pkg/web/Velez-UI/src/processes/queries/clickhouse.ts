import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    AddClickhouseNodeRequest,
    CreateClickhouseDatabaseRequest,
    CreateClickhouseInstanceRequest,
    DeleteClickhouseDatabaseRequest,
} from "@/app/api/velez/clickhouse_api.pb"
import {clickhouseService} from "@/processes/api/clickhouseaas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const CLICKHOUSE_INSTANCES_QUERY_KEY = ["clickhouse-instances"]
function topologyKey(name: string) {
    return ["clickhouse-topology", name]
}

function databasesKey(name: string) {
    return ["clickhouse-databases", name]
}

export function useListClickhouseInstancesQuery() {
    return useQuery({
        queryKey: CLICKHOUSE_INSTANCES_QUERY_KEY,
        queryFn: () => clickhouseService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function CreateClickhouseInstanceMutation() {
    return useMutation({mutationFn: (req: CreateClickhouseInstanceRequest) => clickhouseService.createInstance(req)})
}

export function DropClickhouseInstanceMutation() {
    const client = useQueryClient()

    return useMutation({
        mutationFn: (name: string) => clickhouseService.dropInstance(name),
        onSuccess: () => {
            client.invalidateQueries({queryKey: CLICKHOUSE_INSTANCES_QUERY_KEY})
            client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function GetClickhouseInstanceCredentialsQuery(name: string) {
    return useQuery({
        queryKey: ["clickhouse-credentials", name],
        queryFn: () => clickhouseService.credentials(name),
        enabled: Boolean(name),
    })
}

export function useClickhouseTopologyQuery(name: string) {
    return useQuery({
        queryKey: topologyKey(name),
        queryFn: () => clickhouseService.topology(name),
        enabled: Boolean(name),
    })
}

export function AddClickhouseNodeMutation() {
    const client = useQueryClient()

    return useMutation({
        mutationFn: (req: AddClickhouseNodeRequest) => clickhouseService.addNode(req),
        onSuccess: () => {
            client.invalidateQueries({queryKey: CLICKHOUSE_INSTANCES_QUERY_KEY})
            client.invalidateQueries({queryKey: ["services"]})
            client.invalidateQueries({queryKey: ["clickhouse-topology"]})
        },
    })
}

export function useListClickhouseDatabasesQuery(name: string) {
    return useQuery({
        queryKey: databasesKey(name),
        queryFn: () => clickhouseService.listDatabases(name),
        enabled: Boolean(name),
    })
}

export function CreateClickhouseDatabaseMutation() {
    const client = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateClickhouseDatabaseRequest) => clickhouseService.createDatabase(req),
        onSuccess: (_data, req) => client.invalidateQueries({queryKey: databasesKey(req.instanceName ?? "")}),
    })
}

export function DeleteClickhouseDatabaseMutation() {
    const client = useQueryClient()

    return useMutation({
        mutationFn: (req: DeleteClickhouseDatabaseRequest) => clickhouseService.deleteDatabase(req),
        onSuccess: (_data, req) => client.invalidateQueries({queryKey: databasesKey(req.instanceName ?? "")}),
    })
}
