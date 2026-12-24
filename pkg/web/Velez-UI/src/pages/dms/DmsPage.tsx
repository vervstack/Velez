import {useMemo} from "react"
import {Link} from "react-router-dom"

import cls from "@/pages/dms/DmsPage.module.css"
import {Routes} from "@/app/router/Routes"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useListDmsInstancesQuery} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import S3ListSkeleton from "@/components/S3ListSkeleton/S3ListSkeleton.tsx"
import CreateDmsDialog from "@/pages/dms/components/CreateDmsDialog/CreateDmsDialog.tsx"

export default function DmsPage() {
    const query = useListDmsInstancesQuery()
    const {OpenDialog} = useDialog()
    const instances = useMemo(() => [...(query.data?.instances ?? [])].sort((a, b) =>
        (a.name ?? "").localeCompare(b.name ?? "")), [query.data])

    function handleCreate() {
        OpenDialog(<CreateDmsDialog/>)
    }

    function renderContent() {
        if (query.isLoading) return <S3ListSkeleton/>
        if (query.isError) return <QueryErrorState message="Failed to load DMS instances." onRetry={query.refetch}/>
        if (!instances.length) {
            return <p className={cls.Empty}>No DMS instances yet. Create one to manage domains and DNS records at external providers.</p>
        }
        return (
            <table className={cls.Table}>
                <thead><tr><th>Name</th><th>Engine</th><th>Environment</th><th>Created</th></tr></thead>
                <tbody>{instances.map((instance) => (
                    <tr key={instance.name}>
                        <td><Link to={`${Routes.Service}/${encodeURIComponent(instance.serviceKey || instance.name || "")}`}>{instance.name}</Link></td>
                        <td>{instance.engineType || "-"}</td>
                        <td>{instance.environment || "-"}</td>
                        <td>{instance.createdAt ? new Date(instance.createdAt as never).toLocaleDateString() : "-"}</td>
                    </tr>
                ))}</tbody>
            </table>
        )
    }

    return (
        <div className={cls.DmsPageContainer}>
            <div className={cls.Toolbar}>
                <h1>DMS</h1>
                <Button variant="primary" onClick={handleCreate}>Create DMS</Button>
            </div>
            {renderContent()}
        </div>
    )
}
