import {useState} from "react"
import {ConfirmDialog, Dropdown} from "@vervstack/chures"

import cls from "@/pages/dms/DmsServicePage.module.css"
import type {DnsRecord} from "@/app/api/velez/dms_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {DeleteDmsRecordMutation, ListDmsRecordsQuery, ListDmsZonesQuery} from "@/processes/queries/dms.ts"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import SimpleTable from "@/components/complex/SimpleTable/SimpleTable.tsx"
import DmsRecordDialog from "@/pages/dms/components/DmsRecordDialog/DmsRecordDialog.tsx"

interface Props { instanceName: string }

export default function DmsZones({instanceName}: Props) {
    const zones = ListDmsZonesQuery(instanceName, true)
    const [selected, setSelected] = useState("")
    const zoneId = selected || zones.data?.zones?.[0]?.id || ""
    const records = ListDmsRecordsQuery(instanceName, zoneId)
    const remove = DeleteDmsRecordMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const [error, setError] = useState("")

    function openRecordDialog(record: DnsRecord | null) {
        OpenDialog(<DmsRecordDialog instanceName={instanceName} zoneId={zoneId} record={record}/>)
    }
    function handleDelete(record: DnsRecord) {
        function confirmDelete() {
            return remove.mutateAsync({instanceName, zoneId: record.zoneId || zoneId, recordId: record.id})
                .then(CloseDialog).catch((err: Error) => { CloseDialog(); setError(`Failed to delete record: ${err.message}`) })
        }
        OpenDialog(<ConfirmDialog danger title="Delete DNS record?" message={`Delete ${record.type} record ${record.name}?`}
            confirmLabel="Delete" onConfirm={confirmDelete} onClose={CloseDialog}/>)
    }
    if (zones.isLoading) return <SkeletonLoader shape="block" width="100%" height="8rem"/>
    if (zones.isError) return <QueryErrorState message="Failed to load zones." onRetry={zones.refetch}/>
    const options = (zones.data?.zones || []).map(zone => ({id: zone.id || "", name: `${zone.name || ""}${zone.account ? ` (${zone.account})` : ""}`}))
    const rows = (records.data?.records || []).map(record => ({
        key: record.id || "",
        cells: [record.type, record.name, record.content, record.ttl, record.proxied ? "Yes" : "No"],
        actions: [
            {label: "Edit", icon: "", onClick: () => openRecordDialog(record)},
            {label: "Delete", icon: "", danger: true, onClick: () => handleDelete(record)},
        ],
    }))
    return <div className={cls.Section}>
        {!options.length ? <p>No zones available. Add a token to discover zones.</p> :
            records.isLoading ? <SkeletonLoader shape="block" width="100%" height="8rem"/> : records.isError
                ? <QueryErrorState message="Failed to load DNS records." onRetry={records.refetch}/>
                : <SimpleTable columns={[{label: "Type"}, {label: "Name"}, {label: "Content"}, {label: "TTL"}, {label: "Proxied"}]}
                    rows={rows} onAdd={() => openRecordDialog(null)} addLabel="Create record"
                    emptyText="No DNS records in this zone yet."
                    toolbarLeft={<div style={{width: "20rem"}}><Dropdown label="Zone" options={options} value={[zoneId]}
                        onChange={ids => setSelected(ids[0] || "")}/></div>}/>}
        {error && <p role="alert">{error}</p>}
    </div>
}
