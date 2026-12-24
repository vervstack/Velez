import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    CreateDmsInstanceRequest,
    DropDmsInstanceRequest,
    AddDmsTokenRequest,
    DeleteDmsTokenRequest,
    CreateDmsRecordRequest,
    UpdateDmsRecordRequest,
    DeleteDmsRecordRequest,
    AssignDmsDomainRequest,
    GetDmsTokenCredentialsRequest,
} from "@/app/api/velez/dms_api.pb"
import {dmsService} from "@/processes/api/dms.ts"

export const DMS_INSTANCES_QUERY_KEY = ["dms-instances"]
export const dmsInstanceKey = (name: string) => ["dms-instance", name]
export const dmsTokensKey = (name: string) => ["dms-tokens", name]
export const dmsZonesKey = (name: string) => ["dms-zones", name]
export const dmsRecordsKey = (name: string, zoneId: string) => ["dms-records", name, zoneId]

export function useListDmsInstancesQuery() {
    return useQuery({queryKey: DMS_INSTANCES_QUERY_KEY, queryFn: () => dmsService.listDmsInstances({})})
}

export function useDmsInstanceQuery(name: string) {
    return useQuery({queryKey: dmsInstanceKey(name), queryFn: () => dmsService.getDmsInstance({name}), enabled: !!name})
}

export function ListDmsTokensQuery(instanceName: string, enabled: boolean) {
    return useQuery({queryKey: dmsTokensKey(instanceName),
        queryFn: () => dmsService.listDmsTokens({instanceName}), enabled: enabled && !!instanceName})
}

export function ListDmsZonesQuery(instanceName: string, enabled: boolean) {
    return useQuery({queryKey: dmsZonesKey(instanceName),
        queryFn: () => dmsService.listDmsZones({instanceName}), enabled: enabled && !!instanceName})
}

export function ListDmsRecordsQuery(instanceName: string, zoneId: string) {
    return useQuery({queryKey: dmsRecordsKey(instanceName, zoneId),
        queryFn: () => dmsService.listDmsRecords({instanceName, zoneId}), enabled: !!zoneId})
}

export function CreateDmsInstanceMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateDmsInstanceRequest) => dmsService.createDmsInstance(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: DMS_INSTANCES_QUERY_KEY})
            queryClient.invalidateQueries({queryKey: ["services"]})
            queryClient.invalidateQueries({queryKey: dmsInstanceKey(req.name ?? "")})
        },
    })
}

export function DropDmsInstanceMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: DropDmsInstanceRequest) => dmsService.dropDmsInstance(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: DMS_INSTANCES_QUERY_KEY})
            queryClient.invalidateQueries({queryKey: ["services"]})
            queryClient.invalidateQueries({queryKey: dmsInstanceKey(req.name ?? "")})
        },
    })
}

export function AddDmsTokenMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: AddDmsTokenRequest) => dmsService.addDmsToken(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: dmsTokensKey(req.instanceName ?? "")})
            queryClient.invalidateQueries({queryKey: dmsZonesKey(req.instanceName ?? "")})
        },
    })
}

export function DeleteDmsTokenMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: DeleteDmsTokenRequest) => dmsService.deleteDmsToken(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: dmsTokensKey(req.instanceName ?? "")})
            queryClient.invalidateQueries({queryKey: dmsZonesKey(req.instanceName ?? "")})
        },
    })
}

export function CreateDmsRecordMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateDmsRecordRequest) => dmsService.createDmsRecord(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: dmsRecordsKey(req.instanceName ?? "", req.zoneId ?? "")})
        },
    })
}

export function UpdateDmsRecordMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: UpdateDmsRecordRequest) => dmsService.updateDmsRecord(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: dmsRecordsKey(req.instanceName ?? "", req.zoneId ?? "")})
        },
    })
}

export function DeleteDmsRecordMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: DeleteDmsRecordRequest) => dmsService.deleteDmsRecord(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: dmsRecordsKey(req.instanceName ?? "", req.zoneId ?? "")})
        },
    })
}

export function AssignDmsDomainMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: AssignDmsDomainRequest) => dmsService.assignDmsDomain(req),
        onSuccess: (_data, req) => {
            queryClient.invalidateQueries({queryKey: dmsRecordsKey(req.instanceName ?? "", req.zoneId ?? "")})
        },
    })
}

export function GetDmsTokenCredentialsMutation() {
    return useMutation({
        mutationFn: (req: GetDmsTokenCredentialsRequest) => dmsService.getDmsTokenCredentials(req),
    })
}

