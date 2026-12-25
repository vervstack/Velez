import {useCallback} from "react"

import type {DockerContainer} from "@/app/api/velez"
import {useListContainersQuery} from "@/processes/queries/containers.ts"
import {useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"

export function sidecarNamesForContainer(containers: DockerContainer[], containerId?: string): string[] {
    if (!containerId) return []
    return containers
        .filter(container => container.networkOwnerContainerId === containerId)
        .map(container => container.name ?? "")
        .filter(Boolean)
        .sort()
}

export function useOnboardingNetworkLookup() {
    const candidates = useListOnboardingCandidatesQuery().data
    const containers = useListContainersQuery().data?.containers

    const candidateFor = useCallback(function candidateFor(containerId?: string) {
        return containerId ? candidates?.find(candidate => candidate.containerId === containerId) : undefined
    }, [candidates])
    const sidecarNamesFor = useCallback(function sidecarNamesFor(containerId?: string) {
        return sidecarNamesForContainer(containers ?? [], containerId)
    }, [containers])
    const sidecarContainersFor = useCallback(function sidecarContainersFor(containerId?: string) {
        if (!containerId) return []
        return (containers ?? []).filter((container) => container.networkOwnerContainerId === containerId)
    }, [containers])
    const networkOwnerNameFor = useCallback(function networkOwnerNameFor(container: DockerContainer) {
        if (!container.networkOwnerContainerId) return undefined
        return containers?.find(owner => owner.id === container.networkOwnerContainerId)?.name
    }, [containers])

    return {candidateFor, sidecarNamesFor, sidecarContainersFor, networkOwnerNameFor}
}
