import cls from "@/pages/service/widgets/DindContainersTab.module.css"
import ContainerTable from "@/pages/service/widgets/DindContainerTable.tsx"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {useDindContainersQuery} from "@/processes/queries/dinds.ts"

interface Props { name: string; environment?: string }

export default function DindContainersTab({name, environment}: Props) {
    const query = useDindContainersQuery(name, environment)
    const containers = query.data?.containers ?? []
    return <div className={cls.Container}>
        <div className={cls.Header}>
            <Button variant="secondary" onClick={() => void query.refetch()}>Refresh</Button>
        </div>
        {query.isLoading && <div className={cls.SkeletonStack} aria-busy="true">
            <SkeletonLoader shape="block" width="100%" height="2.75rem"/>
            <SkeletonLoader shape="block" width="100%" height="2.75rem"/>
            <SkeletonLoader shape="block" width="100%" height="2.75rem"/>
        </div>}
        {query.isError && <QueryErrorState onRetry={() => void query.refetch()}/>}
        {!query.isLoading && !query.isError && (containers.length ? <ContainerTable containers={containers}/> :
            <p className={cls.Empty}>No containers inside this Docker daemon.</p>)}
    </div>
}
