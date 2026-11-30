import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {
    CreateWebServerRequest,
    CreateWebServerSiteRequest,
    DropWebServerRequest,
    PutWebServerConfigRequest,
    ReloadWebServerRequest,
    SetWebServerSiteEnabledRequest,
} from "@/app/api/velez/webserver_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {webServerService} from "@/processes/api/webserver.ts"
import {provisioningRefetchInterval} from "@/processes/mappings/provisioning.ts"
import {SERVICES_QUERY_KEY} from "@/processes/queries/services.ts"

export const WEB_SERVERS_QUERY_KEY = ["web-servers"] as const

export function useListWebServersQuery() {
    return useQuery({
        queryKey: WEB_SERVERS_QUERY_KEY,
        queryFn: () => webServerService.listWebServers(),
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function useGetWebServerQuery(name: string) {
    return useQuery({
        queryKey: [...WEB_SERVERS_QUERY_KEY, name],
        queryFn: () => webServerService.getWebServer({name}),
        enabled: Boolean(name),
    })
}

export function useCreateWebServerMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateWebServerRequest) => webServerService.createWebServer(req),
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: WEB_SERVERS_QUERY_KEY})
            void queryClient.invalidateQueries({queryKey: SERVICES_QUERY_KEY})
        },
    })
}

export function useDropWebServerMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: DropWebServerRequest) => webServerService.dropWebServer(req),
        onSuccess: () => {
            void queryClient.invalidateQueries({queryKey: WEB_SERVERS_QUERY_KEY})
            void queryClient.invalidateQueries({queryKey: SERVICES_QUERY_KEY})
        },
    })
}

export function useReloadWebServerMutation() {
    return useMutation({
        mutationFn: (req: ReloadWebServerRequest) => webServerService.reloadWebServer(req),
    })
}

export function useListWebServerConfigsQuery(name: string) {
    return useQuery({
        queryKey: [...WEB_SERVERS_QUERY_KEY, name, "configs"],
        queryFn: () => webServerService.listConfigs({name}),
        enabled: Boolean(name),
    })
}

export function useGetWebServerConfigQuery(name: string, fileName: string) {
    return useQuery({
        queryKey: [...WEB_SERVERS_QUERY_KEY, name, "configs", fileName],
        queryFn: () => webServerService.getConfig({name, fileName}),
        enabled: Boolean(name) && Boolean(fileName),
    })
}

export function usePutWebServerConfigMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: PutWebServerConfigRequest) => webServerService.putConfig(req),
        onSuccess: (_data, req) => {
            void queryClient.invalidateQueries({queryKey: [...WEB_SERVERS_QUERY_KEY, req.name, "configs"]})
        },
    })
}

export function useCreateWebServerSiteMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: CreateWebServerSiteRequest) => webServerService.createSite(req),
        onSuccess: (_data, req) => {
            void queryClient.invalidateQueries({queryKey: [...WEB_SERVERS_QUERY_KEY, req.name, "configs"]})
        },
    })
}

export function useSetWebServerSiteEnabledMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: SetWebServerSiteEnabledRequest) => webServerService.setSiteEnabled(req),
        onSuccess: (_data, req) => {
            void queryClient.invalidateQueries({queryKey: [...WEB_SERVERS_QUERY_KEY, req.name, "configs"]})
        },
    })
}

export async function refreshWebServers() {
    await Promise.all([
        queryClient.invalidateQueries({queryKey: WEB_SERVERS_QUERY_KEY}),
        queryClient.invalidateQueries({queryKey: SERVICES_QUERY_KEY}),
    ])
}
