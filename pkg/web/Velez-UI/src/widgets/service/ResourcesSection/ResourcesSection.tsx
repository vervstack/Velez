import {useMemo} from 'react'
import {Link} from 'react-router-dom'

import type {DockerContainer} from '@/app/api/velez'
import {Routes} from '@/app/router/Routes.ts'
import QueryErrorState from '@/components/complex/QueryErrorState/QueryErrorState.tsx'
import SkeletonLoader from '@/components/base/SkeletonLoader.tsx'
import StatusDot from '@/components/base/StatusDot.tsx'
import {mapContainerStatusToDot, containerStatusLabel} from '@/processes/mappings/containers.ts'
import {serviceContainerFilter, useListContainersQuery} from '@/processes/queries/containers.ts'
import {useGetServiceAboutQuery, useGetServiceGraphQuery, useGetServiceResourcesQuery, useGetVervonomiconQuery} from '@/processes/queries/services'
import {mergeResourcesWithReconciliation} from '@/processes/vervonomicon.ts'
import {getResourceMeta} from '@/processes/api/service.ts'
import cls from '@/widgets/service/ResourcesSection/ResourcesSection.module.css'

import ResourceCard from './ResourceCard'

interface ResourcesSectionProps {
    serviceName: string
}

function networkOwner(container: DockerContainer, containers: Map<string, DockerContainer>): string | undefined {
    const visited = new Set<string>()
    let current = container
    while (current.networkOwnerContainerId && !visited.has(current.networkOwnerContainerId)) {
        visited.add(current.networkOwnerContainerId)
        const owner = containers.get(current.networkOwnerContainerId)
        if (!owner) return current.networkOwnerContainerId
        current = owner
    }
    return current.id
}

export default function ResourcesSection({serviceName}: ResourcesSectionProps) {
    const {data: resources = []} = useGetServiceResourcesQuery(serviceName)
    const {data: docs} = useGetVervonomiconQuery(serviceName, "")
    const aboutQuery = useGetServiceAboutQuery(serviceName)
    const graphQuery = useGetServiceGraphQuery(serviceName)
    const rootsQuery = useListContainersQuery(serviceContainerFilter(serviceName))
    const allContainersQuery = useListContainersQuery()

    const mergedResources = useMemo(
        () => mergeResourcesWithReconciliation(resources, docs?.resourceStatuses ?? [], getResourceMeta),
        [resources, docs],
    )
    const sidecars = aboutQuery.data?.sidecars ?? []
    const sidecarIds = new Set(sidecars.map(sidecar => sidecar.containerId))
    const roots = (rootsQuery.data?.containers ?? []).filter(container => !container.id || !sidecarIds.has(container.id))
    const allContainers = new Map((allContainersQuery.data?.containers ?? []).map(container => [container.id ?? '', container]))
    const rootOwners = new Set(roots.map(root => networkOwner(root, allContainers)).filter(Boolean))
    const dependencies = (graphQuery.data?.outgoing ?? []).filter(node => node.kind === 'service' && node.id)
    const isServiceSpaceEmpty = roots.length === 0 && sidecars.length === 0
    const isExternalEmpty = dependencies.length === 0 && mergedResources.length === 0

    return (
        <div className={cls.ResourcesSectionContainer}>
            <div className={cls.HeaderWrapper}><h2 className={cls.Title}>Resources</h2></div>
            {(rootsQuery.isLoading || aboutQuery.isLoading || allContainersQuery.isLoading) && <SkeletonLoader shape="block" height="6rem"/>}
            {rootsQuery.isError && <QueryErrorState message="Failed to load containers." onRetry={rootsQuery.refetch}/>}
            {aboutQuery.isError && <QueryErrorState message="Failed to load sidecars." onRetry={aboutQuery.refetch}/>}
            {allContainersQuery.isError && <QueryErrorState message="Failed to load container networks." onRetry={allContainersQuery.refetch}/>}
            {!isServiceSpaceEmpty && <h3 className={cls.GroupTitle}>Service space</h3>}
            <div className={cls.Grid}>
                {roots.map(container => (
                    <Link className={cls.Card} key={container.id} to={`${Routes.Container}/${encodeURIComponent(container.id ?? '')}`}>
                        <span className={cls.Name}>
                            <StatusDot status={mapContainerStatusToDot(container.status)} tooltip={containerStatusLabel(container.status)} pulse={false}/>
                            <span>{container.name || container.id}</span>{" "}
                            {container.linkedServiceName && <span className={cls.Chip}>{container.linkedServiceName}</span>}
                        </span>
                        <span className={cls.Detail}>{container.imageName}</span>
                    </Link>
                ))}
                {sidecars.map(sidecar => {
                    const container = allContainers.get(sidecar.containerId)
                    const owner = container && networkOwner(container, allContainers)
                    const isHost = owner !== undefined && rootOwners.has(owner)
                    return (
                        <Link className={cls.Card} key={sidecar.containerId} to={`${Routes.Container}/${encodeURIComponent(sidecar.containerId)}`}>
                            <span className={cls.Name}>
                                {container && <StatusDot status={mapContainerStatusToDot(container.status)} tooltip={containerStatusLabel(container.status)} pulse={false}/>}
                                <span>{sidecar.name}</span>{" "}
                                {isHost && <span className={cls.Chip}>host</span>}
                            </span>
                            <span className={cls.Detail}>{sidecar.imageName}</span>
                        </Link>
                    )
                })}
            </div>
            {!isExternalEmpty && <h3 className={cls.GroupTitle}>External resources</h3>}
            <div className={cls.Grid}>
                {dependencies.map(node => (
                    <Link className={cls.Card} key={node.id} to={`${Routes.Service}/${encodeURIComponent(node.id)}`}>
                        <span className={cls.Name}>{node.id}</span><span className={cls.Detail}>Service</span>
                    </Link>
                ))}
                {mergedResources.map(resource => <ResourceCard key={resource.name} resource={resource}/>)}
            </div>
            {graphQuery.isError && <QueryErrorState message="Failed to load dependencies." onRetry={graphQuery.refetch}/>}
        </div>
    )
}
