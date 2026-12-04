import CollapsibleListSection from "@/components/CollapsibleListSection/CollapsibleListSection.tsx"
import {useMemo} from 'react'

import {useGetServiceResourcesQuery, useGetVervonomiconQuery} from '@/processes/queries/services'
import {mergeResourcesWithReconciliation} from '@/processes/vervonomicon.ts'
import {getResourceMeta} from '@/processes/api/service.ts'
import {useEnvironmentStore} from '@/app/hooks/environment/Environment.ts'
import cls from '@/widgets/service/ResourcesSection/ResourcesSection.module.css'

import ResourceCard from './ResourceCard'

interface ResourcesSectionProps {
    serviceName: string
}

export default function ResourcesSection({serviceName}: ResourcesSectionProps) {
    const selectedEnvironment = useEnvironmentStore(state => state.selectedEnvironment)
    const {data: resources = []} = useGetServiceResourcesQuery(serviceName)
    const {data: docs} = useGetVervonomiconQuery(serviceName, selectedEnvironment)

    const mergedResources = useMemo(
        () => mergeResourcesWithReconciliation(resources, docs?.resourceStatuses ?? [], getResourceMeta),
        [resources, docs],
    )

    return (
        <div className={cls.ResourcesSectionContainer}>
            <CollapsibleListSection title="Resources" subtitle="External dependencies attached to this service" items={mergedResources}
                searchableText={resource => `${resource.name} ${resource.type} ${resource.status}`}
                emptyMessage="No resources configured"
                renderList={items => <div className={cls.Grid}>{items}</div>}
                renderItem={resource => <ResourceCard key={resource.name} resource={resource}/>}/>
        </div>
    )
}
