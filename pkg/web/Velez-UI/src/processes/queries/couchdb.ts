import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    CreateCouchdbInstanceRequest,
    CreateCouchdbDatabaseRequest,
    DeleteCouchdbDatabaseRequest,
    SetupCouchdbReplicationRequest,
} from "@/app/api/velez/couchdb_api.pb"
import {couchdbService} from "@/processes/api/couchdbaas.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const COUCHDB_INSTANCES_QUERY_KEY = ["couchdb-instances"]
const databasesKey = (name: string) => ["couchdb-databases", name]

export function useListCouchdbInstancesQuery() {
    return useQuery({
        queryKey: COUCHDB_INSTANCES_QUERY_KEY,
        queryFn: () => couchdbService.listInstances(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function CreateCouchdbInstanceMutation() {
    return useMutation({mutationFn: (req: CreateCouchdbInstanceRequest) => couchdbService.createInstance(req)})
}

export function DropCouchdbInstanceMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => couchdbService.dropInstance(name),
        onSuccess: () => {
            client.invalidateQueries({queryKey: COUCHDB_INSTANCES_QUERY_KEY})
            client.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function GetCouchdbInstanceCredentialsQuery(name: string) {
    return useQuery({queryKey: ["couchdb-credentials", name], queryFn: () => couchdbService.credentials(name), enabled: false})
}

export function useListCouchdbDatabasesQuery(name: string) {
    return useQuery({queryKey: databasesKey(name), queryFn: () => couchdbService.listDatabases(name)})
}

export function CreateCouchdbDatabaseMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: CreateCouchdbDatabaseRequest) => couchdbService.createDatabase(req),
        onSuccess: (_data, req) => client.invalidateQueries({queryKey: databasesKey(req.instanceName ?? "")}),
    })
}

export function DeleteCouchdbDatabaseMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: DeleteCouchdbDatabaseRequest) => couchdbService.deleteDatabase(req),
        onSuccess: (_data, req) => client.invalidateQueries({queryKey: databasesKey(req.instanceName ?? "")}),
    })
}

export const COUCHDB_REPLICATION_KEY = ["couchdb-replication"]
const replicationKey = (name: string) => ["couchdb-replication", name]

export function useCouchdbReplicationStatusQuery(name: string) {
    return useQuery({
        queryKey: replicationKey(name),
        queryFn: () => couchdbService.replicationStatus(name),
        enabled: Boolean(name),
        refetchInterval: 15000,
    })
}

export function SetupCouchdbReplicationMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (req: SetupCouchdbReplicationRequest) => couchdbService.setupReplication(req),
        onSuccess: (_data, req) => client.invalidateQueries({queryKey: replicationKey(req.targetInstance ?? "")}),
    })
}

export function DeleteCouchdbReplicationMutation() {
    const client = useQueryClient()
    return useMutation({
        mutationFn: (name: string) => couchdbService.deleteReplication(name),
        onSuccess: (_data, name) => client.invalidateQueries({queryKey: replicationKey(name)}),
    })
}
