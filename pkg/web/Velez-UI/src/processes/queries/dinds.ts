import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    CreateDindRequest, IssueDindCertificateRequest, SetDindSocketExposureRequest, UpdateDindPortsRequest,
} from "@/app/api/velez/dind_api.pb"
import {dindsService} from "@/processes/api/dinds.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"

export const DINDS_QUERY_KEY = ["dinds"]

export function useListDindsQuery(enabled = true) {
    return useQuery({
        queryKey: DINDS_QUERY_KEY,
        queryFn: () => dindsService.listDinds(),
        enabled,
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function CreateDindMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateDindRequest) => dindsService.createDind(req),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: DINDS_QUERY_KEY})
            queryClient.invalidateQueries({queryKey: ["services"]})
        },
    })
}

export function DropDindMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (name: string) => dindsService.dropDind(name),
        onSuccess: (_data, name) => {
            queryClient.invalidateQueries({queryKey: DINDS_QUERY_KEY})
            queryClient.invalidateQueries({queryKey: ["services"]})
            queryClient.invalidateQueries({queryKey: ["service", "name", name]})
        },
    })
}

export function useDindCertificateQuery(name: string, environment?: string) {
    return useQuery({
        queryKey: ["dinds", "certificate", name],
        queryFn: () => dindsService.getDindCertificate({name, environment}),
        enabled: !!name,
        refetchInterval: 5000,
    })
}

export function useDindContainersQuery(name: string, environment?: string) {
    return useQuery({
        queryKey: ["dinds", "containers", name],
        queryFn: () => dindsService.listDindContainers({name, environment}),
        enabled: !!name,
    })
}

function useDindInvalidation() {
    const client = useQueryClient()
    return () => {
        client.invalidateQueries({queryKey: DINDS_QUERY_KEY})
        client.invalidateQueries({queryKey: ["services"]})
        client.invalidateQueries({queryKey: ["service"]})
    }
}

export function IssueDindCertificateMutation() {
    const onSuccess = useDindInvalidation()
    return useMutation({
        mutationFn: (req: IssueDindCertificateRequest) => dindsService.issueDindCertificate(req), onSuccess,
    })
}

export function UpdateDindPortsMutation() {
    const onSuccess = useDindInvalidation()
    return useMutation({mutationFn: (req: UpdateDindPortsRequest) => dindsService.updateDindPorts(req), onSuccess})
}

export function SetDindSocketExposureMutation() {
    const onSuccess = useDindInvalidation()
    return useMutation({
        mutationFn: (req: SetDindSocketExposureRequest) => dindsService.setDindSocketExposure(req), onSuccess,
    })
}
