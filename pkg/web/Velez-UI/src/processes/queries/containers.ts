import {keepPreviousData, queryOptions, useMutation, useQuery, useQueryClient} from '@tanstack/react-query'

import {
    ContainerFilter,
    ContainerFilterField,
    FinishOnboardingRequest,
    PreviewRegisterContainerRequest,
    RegisterContainerRequest,
} from '@/app/api/velez'
import {useDebouncedValue} from '@/app/hooks/useDebouncedValue'
import {
    FetchContainers,
    FetchContainer,
    FetchImageVersions,
    FetchImageVersionsForImage,
    velezService,
} from '@/processes/api/velez'

export const CONTAINERS_QUERY_KEY = ['containers'] as const
export const CONTAINER_QUERY_KEY = ['container'] as const
export const IMAGE_VERSIONS_QUERY_KEY = ['image-versions'] as const
export const REGISTER_PREVIEW_QUERY_KEY = ['register-preview'] as const

export function serviceContainerFilter(serviceName: string): ContainerFilter[] {
    return [{field: ContainerFilterField.service, value: serviceName}]
}

const REGISTER_PREVIEW_DEBOUNCE_MS = 300

export function useListContainersQuery(filters?: ContainerFilter[]) {
    return useQuery({
        queryKey: [...CONTAINERS_QUERY_KEY, filters] as const,
        queryFn: () => FetchContainers(filters),
    })
}

export function useGetContainerQuery(id: string, enabled = true) {
    return useQuery({
        queryKey: [...CONTAINER_QUERY_KEY, id] as const,
        queryFn: () => FetchContainer(id),
        enabled,
    })
}

export function useStartContainerMutation() {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (id: string) => velezService.startContainer(id),
        onSuccess: (_data, id) => {
            queryClient.invalidateQueries({queryKey: [...CONTAINER_QUERY_KEY, id]})
            queryClient.invalidateQueries({queryKey: CONTAINERS_QUERY_KEY})
        },
    })
}

export function useStopContainerMutation() {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (id: string) => velezService.stopContainer(id),
        onSuccess: (_data, id) => {
            queryClient.invalidateQueries({queryKey: [...CONTAINER_QUERY_KEY, id]})
            queryClient.invalidateQueries({queryKey: CONTAINERS_QUERY_KEY})
        },
    })
}

export function useRestartContainerMutation() {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (id: string) => velezService.restartContainer(id),
        onSuccess: (_data, id) => {
            queryClient.invalidateQueries({queryKey: [...CONTAINER_QUERY_KEY, id]})
            queryClient.invalidateQueries({queryKey: CONTAINERS_QUERY_KEY})
        },
    })
}

export function useDropContainerMutation() {
    const queryClient = useQueryClient()
    return useMutation({
        mutationFn: (id: string) => velezService.dropContainer(id),
        onSuccess: (_data, id) => {
            queryClient.invalidateQueries({queryKey: [...CONTAINER_QUERY_KEY, id], refetchType: 'none'})
            queryClient.invalidateQueries({queryKey: CONTAINERS_QUERY_KEY})
        },
    })
}

export function RegisterContainerMutation() {
    return useMutation({
        mutationFn: (req: RegisterContainerRequest) => velezService.registerContainer(req),
    })
}

export function useImageVersionsQuery(containerId: string, enabled = true) {
    return useQuery({
        queryKey: [...IMAGE_VERSIONS_QUERY_KEY, containerId] as const,
        queryFn: () => FetchImageVersions(containerId),
        enabled,
    })
}

export function imageVersionsForRepoQueryOptions(repo: string) {
    return queryOptions({
        queryKey: [...IMAGE_VERSIONS_QUERY_KEY, 'repo', repo] as const,
        queryFn: () => FetchImageVersionsForImage(repo),
        enabled: repo.trim().length > 0,
        staleTime: 60_000,
    })
}

export function useRegisterPreviewQuery(request: PreviewRegisterContainerRequest | null) {
    const debounced = useDebouncedValue(request, REGISTER_PREVIEW_DEBOUNCE_MS)

    return useQuery({
        queryKey: [...REGISTER_PREVIEW_QUERY_KEY, debounced] as const,
        queryFn: () => velezService.previewRegisterContainer(debounced as PreviewRegisterContainerRequest),
        enabled: debounced !== null,
        placeholderData: keepPreviousData,
    })
}

export function FinishOnboardingMutation() {
    return useMutation({
        mutationFn: (req: FinishOnboardingRequest) => velezService.finishOnboarding(req),
    })
}
