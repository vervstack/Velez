import cls from "@/pages/vcn/components/VcnManagement.module.css"
import type {VcnPreauthKey} from "@/app/api/velez/verv_closed_network.pb.ts"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {formatContainerTimestamp} from "@/processes/mappings/containers.ts"
import {useVcnPreauthKeysQuery} from "@/processes/queries/vcn.ts"

interface Props {
    networkId: string
    namespaceId: string
}

export default function VcnPreauthKeyList({networkId, namespaceId}: Props) {
    const query = useVcnPreauthKeysQuery(networkId, namespaceId)

    function renderRow(entry: VcnPreauthKey) {
        const maskedKey = entry.key?.endsWith("-***") ? entry.key : "***"

        return (
            <tr key={entry.id}>
                <th className={cls.Mono} scope="row">{entry.id || "—"}</th>
                <td className={cls.Mono}>{maskedKey}</td>
                <td>{entry.reusable ? "Yes" : "No"}</td>
                <td>{entry.ephemeral ? "Yes" : "No"}</td>
                <td>{entry.used ? "Yes" : "No"}</td>
                <td>{formatContainerTimestamp(entry.expiration)}</td>
            </tr>
        )
    }

    function renderHeader() {
        return (
            <thead>
                <tr>
                    <th scope="col">ID</th>
                    <th scope="col">Masked key</th>
                    <th scope="col">Reusable</th>
                    <th scope="col">Ephemeral</th>
                    <th scope="col">Used</th>
                    <th scope="col">Expires</th>
                </tr>
            </thead>
        )
    }

    if (query.isFetching && !query.data) return <SkeletonLoader shape="card" height="5rem"/>
    if (query.isError) {
        const message = query.error.message || "Failed to load preauth keys."
        return <QueryErrorState message={message} onRetry={query.refetch}/>
    }
    if (!query.data?.length) return <p className={cls.EmptyMessage}>No preauth keys for this user.</p>

    return (
        <div className={cls.TableWrapper}>
            <table className={cls.Table} aria-label="Headscale preauth keys">
                {renderHeader()}
                <tbody>{query.data.map(renderRow)}</tbody>
            </table>
        </div>
    )
}
