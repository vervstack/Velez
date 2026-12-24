import {useMutation, useQuery, useQueryClient} from "@tanstack/react-query"

import type {RemoveWhitelistedImageRequest, UpdateSettingsRequest} from "@/app/api/velez/settings_api.pb"
import {settingsService} from "@/processes/api/settings.ts"

export {SelfUpgradeTrack} from "@/app/api/velez/settings_api.pb"
export type {GetSettingsResponse, UpdateSettingsRequest, UpdateSettingsResponse} from "@/app/api/velez/settings_api.pb"

export const SETTINGS_QUERY_KEY = ["settings"]
const SYSBOX_STATUS_QUERY_KEY = ["sysbox_status"]
const WHITELISTED_IMAGES_QUERY_KEY = ["whitelisted_images"]
const ADDRESSES_REBUILD_STATUS_QUERY_KEY = ["addresses_rebuild_status"]
const REBUILD_POLL_INTERVAL_MS = 1000

export function useGetSettingsQuery() {
    return useQuery({
        queryKey: SETTINGS_QUERY_KEY,
        queryFn: () => settingsService.getSettings(),
    })
}

export function UpdateSettingsMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: UpdateSettingsRequest) => settingsService.updateSettings(req),
        onSettled: () => {
            queryClient.invalidateQueries({queryKey: SETTINGS_QUERY_KEY})
        },
    })
}

export function useSysboxStatusQuery() {
    return useQuery({
        queryKey: SYSBOX_STATUS_QUERY_KEY,
        queryFn: () => settingsService.getSysboxStatus(),
    })
}

export function RunSysboxSmokeTestMutation() {
    return useMutation({
        mutationFn: () => settingsService.runSysboxSmokeTest(),
    })
}

export function useAddressesRebuildStatusQuery() {
    return useQuery({
        queryKey: ADDRESSES_REBUILD_STATUS_QUERY_KEY,
        queryFn: () => settingsService.getAddressesRebuildStatus(),
        refetchInterval: (query) => query.state.data?.isRunning ? REBUILD_POLL_INTERVAL_MS : false,
    })
}

export function RebuildAddressesMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: () => settingsService.rebuildAddresses(),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: ADDRESSES_REBUILD_STATUS_QUERY_KEY})
        },
    })
}

export function useListWhitelistedImagesQuery() {
    return useQuery({
        queryKey: WHITELISTED_IMAGES_QUERY_KEY,
        queryFn: () => settingsService.listWhitelistedImages(),
    })
}

export function RemoveWhitelistedImageMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (req: RemoveWhitelistedImageRequest) => settingsService.removeWhitelistedImage(req),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: WHITELISTED_IMAGES_QUERY_KEY})
        },
    })
}

const DAEMON_CONFIG_QUERY_KEY = ["daemon_config"]

export function useGetDaemonConfigQuery(isPolling: boolean) {
    return useQuery({
        queryKey: DAEMON_CONFIG_QUERY_KEY,
        queryFn: () => settingsService.getDaemonConfig(),
        retry: false,
        refetchInterval: isPolling ? 2000 : false,
    })
}

export function SetupDaemonConfigMutation() {
    return useMutation({
        mutationFn: () => settingsService.setupDaemonConfig(),
    })
}

export function SaveDaemonConfigMutation() {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: (content: string) => settingsService.saveDaemonConfig({content}),
        onSuccess: () => {
            queryClient.invalidateQueries({queryKey: DAEMON_CONFIG_QUERY_KEY})
        },
    })
}

export function useListResourceBoxesQuery() {
    return useQuery({
        queryKey: ["resource-boxes"],
        queryFn: () => settingsService.listResourceBoxes(),
    })
}
