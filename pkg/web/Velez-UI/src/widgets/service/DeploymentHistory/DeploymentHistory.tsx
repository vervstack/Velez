import {DeploymentInfo} from '@/app/api/velez'
import CollapsibleListSection from '@/components/CollapsibleListSection/CollapsibleListSection.tsx'
import DeployRow from '@/widgets/service/DeploymentHistory/DeployRow'
import cls from '@/widgets/service/DeploymentHistory/DeploymentHistory.module.css'

interface DeploymentHistoryProps {
    deployments: DeploymentInfo[]
    currentDeploymentId?: string
}

export default function DeploymentHistory({deployments, currentDeploymentId}: DeploymentHistoryProps) {
    return <div className={cls.DeploymentHistoryContainer}>
        <CollapsibleListSection title="Deployments" items={deployments} emptyMessage="No deployments yet."
            searchableText={dep => `${dep.id ?? ''} ${dep.image ?? ''} ${dep.imageDigest ?? ''} ${dep.triggeredBy ?? ''} ${dep.specId ?? ''} ${dep.createdAt?.seconds ? new Date(Number(dep.createdAt.seconds) * 1000).toLocaleString() : ''}`}
            renderList={items => <div className={cls.TableWrapper}>
                <div className={cls.HeaderRow}>
                    <div className={cls.HeaderCell}>id</div><div className={cls.HeaderCell}>version</div>
                    <div className={cls.HeaderCell}>deployed at</div><div className={cls.HeaderCell}>by</div>
                    <div className={cls.HeaderCell}>commit · branch</div><div className={cls.HeaderCell}>env</div>
                    <div className={cls.HeaderCell}>actions</div>
                </div><div className={cls.RowsWrapper}>{items}</div>
            </div>}
            renderItem={(dep, index) => <DeployRow key={dep.id ?? index} deployment={dep}
                isCurrent={!!currentDeploymentId && dep.id === currentDeploymentId}
                isLast={deployments.indexOf(dep) === deployments.length - 1}
                prevDeployId={deployments.indexOf(dep) > 0 ? deployments[deployments.indexOf(dep) - 1].id : undefined}/>}/>
    </div>
}
