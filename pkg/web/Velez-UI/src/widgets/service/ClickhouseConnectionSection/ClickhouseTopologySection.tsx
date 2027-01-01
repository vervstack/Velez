import {Link} from "react-router-dom"

import cls from "@/widgets/service/ClickhouseConnectionSection/ClickhouseTopologySection.module.css"
import {Routes} from "@/app/router/Routes.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import AddClickhouseNodeDialog from "@/dialogs/AddClickhouseNodeDialog/AddClickhouseNodeDialog.tsx"
import {useClickhouseTopologyQuery} from "@/processes/queries/clickhouse.ts"

interface Props {
    serviceName: string
}

export default function ClickhouseTopologySection({serviceName}: Props) {
    const query = useClickhouseTopologyQuery(serviceName)
    const {OpenDialog} = useDialog()

    function handleAddNode() {
        OpenDialog(<AddClickhouseNodeDialog targetName={serviceName}/>)
    }

    function renderBody() {
        if (query.isLoading) return <SkeletonLoader shape="block" height="6rem"/>
        if (query.isError || !query.data) {
            return <QueryErrorState message="Failed to load ClickHouse topology." onRetry={() => query.refetch()}/>
        }

        const data = query.data
        const keeperIds = (data.keeperServerIds ?? []).join(", ") || "—"

        return (
            <div className={cls.ShardsWrapper}>
                <span className={cls.Meta}>Group: {data.group || "-"} · Keeper server IDs: {keeperIds}</span>
                {(data.shards ?? []).map((shard) => (
                    <div key={shard.shard ?? 0} className={cls.ShardBlock}>
                        <strong>{`Shard ${shard.shard ?? 1}`}</strong>
                        {(shard.replicas ?? []).map((replica) => (
                            <div key={replica.name} className={cls.ReplicaRow}>
                                <Link to={`${Routes.Service}/${encodeURIComponent(replica.name ?? "")}`}>
                                    {replica.replicaName || replica.name}
                                </Link>
                                <span>{replica.nativeEndpoint || "-"}</span>
                                <span>{replica.httpEndpoint || "-"}</span>
                                <span>{replica.status || "-"}</span>
                            </div>
                        ))}
                    </div>
                ))}
            </div>
        )
    }

    return (
        <section className={cls.ClickhouseTopologySectionContainer}>
            <div className={cls.Header}>
                <h3 className={cls.Title}>Topology</h3>
                <Button size="action" onClick={handleAddNode}>Add node</Button>
            </div>
            {renderBody()}
        </section>
    )
}
