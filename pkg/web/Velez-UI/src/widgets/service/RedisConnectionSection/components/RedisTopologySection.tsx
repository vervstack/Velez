import cls from "@/widgets/service/RedisConnectionSection/components/RedisTopologySection.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useGetRedisTopologyQuery} from "@/processes/queries/redis.ts"
import AddRedisDialog from "@/dialogs/AddRedisDialog/AddRedisDialog.tsx"
import Button from "@/components/base/Button.tsx"
import PlusIcon from "@/components/base/icons/PlusIcon.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import S3ListSkeleton from "@/components/S3ListSkeleton/S3ListSkeleton.tsx"

interface Props {
    serviceName: string
}

export default function RedisTopologySection({serviceName}: Props) {
    const query = useGetRedisTopologyQuery(serviceName)
    const {OpenDialog} = useDialog()

    function handleAddNode() {
        OpenDialog(<AddRedisDialog targetName={serviceName}/>)
    }

    function handleRetry() {
        void query.refetch()
    }

    const nodes = query.data?.nodes ?? []
    const isMultiNode = nodes.length >= 2

    return (
        <div className={cls.RedisTopologySectionContainer}>
            <div className={cls.HeaderRow}>
                <h3 className={cls.Title}>Topology</h3>
                <Button variant="secondary" size="action" leftIcon={<PlusIcon/>} onClick={handleAddNode}>
                    Add node
                </Button>
            </div>
            {query.isLoading && <S3ListSkeleton/>}
            {query.isError && <QueryErrorState message="Failed to load Redis topology." onRetry={handleRetry}/>}
            {query.data && (
                <div className={cls.Content}>
                    <div className={cls.MetaRow}>
                        <span>Group: {query.data.group || "—"}</span>
                        <span>Current master: {query.data.currentMasterEndpoint || "—"}</span>
                    </div>
                    <div className={cls.NodeList}>
                        {nodes.map((node) => (
                            <div className={cls.NodeRow} key={node.name}>
                                <strong>{node.displayName || node.name}</strong>
                                <span>{node.role || "master"}</span>
                                <span className={cls.Endpoint}>{node.endpoint || "—"}</span>
                                <span>{node.status || "—"}</span>
                            </div>
                        ))}
                    </div>
                    {isMultiNode && (
                        <p className={cls.Note}>
                            Two-node Sentinel quorum needs both Sentinels online; 3 nodes tolerate a full host failure.
                        </p>
                    )}
                </div>
            )}
        </div>
    )
}
