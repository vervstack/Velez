import {useMemo} from "react"
import {Link} from "react-router-dom"

import cls from "@/pages/dms/DmsPage.module.css"
import {Routes} from "@/app/router/Routes"
import type {DmsInstance} from "@/app/api/velez/dms_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useListDmsInstancesQuery} from "@/processes/queries/dms.ts"
import CreateDmsDialog from "@/pages/dms/components/CreateDmsDialog/CreateDmsDialog.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"

const COLUMNS = ["Name", "Engine", "Created"]
const COLUMNS_TEMPLATE = "2fr 1fr 1fr"

function DmsListItem({item}: {item: DmsInstance}) {
    return (
        <div className={cls.DmsItemRow}>
            <Link to={`${Routes.Service}/${encodeURIComponent(item.serviceKey || item.name || "")}`}>{item.name}</Link>
            <span>{item.engineType || "-"}</span>
            <span>{item.createdAt ? new Date(item.createdAt as never).toLocaleDateString() : "-"}</span>
        </div>
    )
}

export default function DmsPage() {
    const query = useListDmsInstancesQuery()
    const {OpenDialog} = useDialog()
    const items = useMemo(() => [...(query.data?.instances ?? [])].sort((a, b) =>
        (a.name ?? "").localeCompare(b.name ?? "")), [query.data])

    function handleCreate() {
        OpenDialog(<CreateDmsDialog/>)
    }

    function useItems(): InstanceListData<DmsInstance> {
        return {items, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="DMS"
            noun="DMS instance"
            createLabel="Create DMS"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={DmsListItem}
            errorMessage="Failed to load DMS instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
        />
    )
}
