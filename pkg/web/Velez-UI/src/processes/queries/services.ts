import {useMutation, useQuery, useQueryClient, keepPreviousData} from '@tanstack/react-query'
import {serviceService} from '@/processes/api/service'
import {useToaster} from "@/app/hooks/toaster/Toaster.ts";
import {provisioningRefetchInterval} from '@/processes/mappings/provisioning'
import {queryClient} from "@/app/queryClient.ts"

export const SERVICES_QUERY_KEY = ['services'] as const
const ONBOARDING_CANDIDATES_QUERY_KEY = ["onboarding-candidates"] as const

const LIST_REQ = {paging: {limit: '50', offset: '0'}}

export function useListOnboardingCandidatesQuery() {
    return useQuery({
        queryKey: ONBOARDING_CANDIDATES_QUERY_KEY,
        queryFn: function listCandidates() {
            return serviceService.listOnboardingCandidates()
        },
        staleTime: 30_000,
    })
}

export function refreshOnboardingCandidates() {
    return queryClient.invalidateQueries({queryKey: ONBOARDING_CANDIDATES_QUERY_KEY})
}

export function handleOnboardingError(message: string) {
    if (message.includes("This container is no longer eligible for onboarding")) {
        void refreshOnboardingCandidates()
    }
}

export function useListServicesQuery(includeInternal: boolean = false) {
    return useQuery({
        queryKey: ['services', {includeInternal}] as const,
        queryFn: () => serviceService.listServices({...LIST_REQ, includeInternal}),
        placeholderData: keepPreviousData,
        refetchInterval: (query) => provisioningRefetchInterval(query.state.data?.provisioning),
    })
}

export function GetServiceByNameQuery(name: string, enabled = true) {
    return useQuery({
        queryKey: ['service', 'name', name] as const,
        queryFn: () => serviceService.getServiceByName(name),
        enabled,
    })
}

export function GetServiceProxyQuery(name: string) {
    return useQuery({
        queryKey: ['service', 'proxy', name] as const,
        queryFn: () => serviceService.fetchServiceProxy(name),
    })
}

export function ListDeploymentsByServiceNameQuery(serviceName: string) {
    const toaster = useToaster();

    return useQuery({
        queryKey: ['deployments', serviceName] as const,
        queryFn: () => serviceService
            .fetchDeploymentsByServiceName(serviceName)
            .catch(toaster.catchGrpc),
    })
}

export function useGetServiceAboutQuery(name: string) {
    return useQuery({
        queryKey: ['service', 'about', name] as const,
        queryFn: () => serviceService.fetchServiceAbout(name),
    })
}

export function useGetServiceMetricsQuery(serviceName: string) {
    return useQuery({
        queryKey: ['service-metrics', serviceName] as const,
        queryFn: () => serviceService.fetchServiceMetrics(serviceName),
    })
}

export function useGetServiceResourcesQuery(serviceName: string) {
    return useQuery({
        queryKey: ['service-resources', serviceName] as const,
        queryFn: () => serviceService.fetchServiceResources(serviceName),
    })
}

export function useGetServiceGraphQuery(serviceName: string) {
    const toaster = useToaster()
    return useQuery({
        queryKey: ['service-graph', serviceName] as const,
        queryFn: () =>
            serviceService.fetchServiceGraph(serviceName)
                .catch(toaster.catchGrpc),
        enabled: !!serviceName,
    })
}

export function useListServiceEnvsQuery(serviceName: string) {
    return useQuery({
        queryKey: ['service-envs', serviceName] as const,
        queryFn: () => serviceService.fetchServiceEnvironments(serviceName),
        enabled: !!serviceName,
    })
}

export function useGetVervonomiconQuery(serviceName: string, environment?: string) {
    return useQuery({
        queryKey: ['vervonomicon', serviceName] as const,
        queryFn: () => serviceService.fetchVervonomicon(serviceName, environment),
        enabled: !!serviceName,
    })
}

export function useBuildVervonomiconMutation(serviceName: string, environment?: string) {
    const queryClient = useQueryClient()

    return useMutation({
        mutationFn: () => serviceService.buildVervonomicon(serviceName, environment),
        onSuccess: () => queryClient.invalidateQueries({queryKey: ["vervonomicon", serviceName]}),
    })
}
