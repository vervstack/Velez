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
            <div className={cls.HeaderWrapper}><h2 className={cls.Title}>Resources</h2><p className={cls.Subtitle}>External dependencies attached to this service</p></div>
            {mergedResources.length === 0 ? <p className={cls.Empty}>No resources configured</p> :
                <div className={cls.Grid}>{mergedResources.map(resource => <ResourceCard key={resource.name} resource={resource}/>)}</div>}
        </div>
    )
}
