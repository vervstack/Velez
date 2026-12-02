import {queryOptions, useMutation, useQuery, useQueryClient} from '@tanstack/react-query'
import {controlPlaneService} from '@/processes/api/control_plane'
import {FetchNodeHardware, velezService} from '@/processes/api/velez.ts'
import {GetInitReq} from '@/processes/api/api.ts'
import {RegistryType, VervPluginState, VervPluginType} from "@/app/api/velez";

const ENVIRONMENTS_QUERY_KEY = ["environments"];
const REGISTRIES_QUERY_KEY = ["registries"];

export function ListNodesQuery() {
    return useQuery({
        queryKey: ["nodes"],
        queryFn: () => controlPlaneService.listNodes(),
    })
}

export function nodesSidebar() {
    return queryOptions({
        queryKey: ["nodes_main_layout"],
        queryFn: () => controlPlaneService.listNodes(),
    })
}

export function ListPluginsQuery() {
    return useQuery({
        queryKey: ["plugins"],
        queryFn: () => controlPlaneService.listPlugins(),
    })
}

export function ListEnvironmentsQuery(isEnabled = true) {
    return useQuery({
        queryKey: ENVIRONMENTS_QUERY_KEY,
        queryFn: () => controlPlaneService.listEnvironments(),
        enabled: isEnabled,
    })
}

export function CreateEnvironmentMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: ({name, suffix}: { name: string, suffix?: string }) =>
            controlPlaneService.createEnvironment(name, suffix),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: ENVIRONMENTS_QUERY_KEY})
        },
    })
}

export function UpdateEnvironmentMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: ({id, name, suffix}: { id: string, name: string, suffix?: string }) =>
            controlPlaneService.updateEnvironment(id, name, suffix),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: ENVIRONMENTS_QUERY_KEY})
        },
    })
}

export function DeleteEnvironmentMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (id: string) => controlPlaneService.deleteEnvironment(id),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: ENVIRONMENTS_QUERY_KEY})
        },
    })
}

export function ListRegistriesQuery() {
    return useQuery({
        queryKey: REGISTRIES_QUERY_KEY,
        queryFn: () => controlPlaneService.listRegistries(),
    })
}

export function CreateRegistryMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (
            {name, type, url, username, secret, isDefault}:
                {name: string, type: RegistryType, url?: string, username?: string, secret?: string, isDefault?: boolean}
        ) => controlPlaneService.createRegistry(name, type, url, username, secret, isDefault),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: REGISTRIES_QUERY_KEY})
        },
    })
}

export function UpdateRegistryMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (
            {id, name, type, url, username, secret, isDefault}:
                {
                    id: string, name: string, type?: RegistryType, url?: string, username?: string,
                    secret?: string, isDefault?: boolean
                }
        ) => controlPlaneService.updateRegistry(id, name, type, url, username, secret, isDefault),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: REGISTRIES_QUERY_KEY})
        },
    })
}

export function DeleteRegistryMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (id: string) => controlPlaneService.deleteRegistry(id),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: REGISTRIES_QUERY_KEY})
        },
    })
}

export function SelfRedeployMutation() {
    return useMutation({
        mutationFn: (image: string) => velezService.selfRedeploy(image),
    })
}

export function hardwareQueryOptions() {
    return queryOptions({
        queryKey: ["hardware"] as const,
        queryFn: () => FetchNodeHardware(GetInitReq()),
        staleTime: 5 * 60 * 1000,
    })
}

export function NodeHardwareQuery() {
    return useQuery(hardwareQueryOptions())
}

export function IsStatefullModeEnabled(): boolean {
    return ListPluginsQuery().data
        ?.find(p =>
            p.type == VervPluginType.statefull_pg &&
            p.state == VervPluginState.running)
        !== undefined;
}
