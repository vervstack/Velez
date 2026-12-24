import {useState} from "react"
import {Checkbox, ConfirmDialog, Dropdown} from "@vervstack/chures"

import cls from "@/pages/dms/DmsServicePage.module.css"
import type {DnsRecord} from "@/app/api/velez/dms_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {CreateDmsRecordMutation, DeleteDmsRecordMutation, ListDmsRecordsQuery, ListDmsZonesQuery, UpdateDmsRecordMutation} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"

interface Props { instanceName: string }
const types = ["A", "AAAA", "CNAME"].map(name => ({id: name, name}))

export default function DmsZones({instanceName}: Props) {
    const zones = ListDmsZonesQuery(instanceName, true)
    const [selected, setSelected] = useState("")
    const zoneId = selected || zones.data?.zones?.[0]?.id || ""
    const records = ListDmsRecordsQuery(instanceName, zoneId)
    const create = CreateDmsRecordMutation()
    const update = UpdateDmsRecordMutation()
    const remove = DeleteDmsRecordMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const [editing, setEditing] = useState<DnsRecord | null>(null)
    const [type, setType] = useState("A")
    const [name, setName] = useState("")
    const [content, setContent] = useState("")
    const [ttl, setTtl] = useState("1")
    const [proxied, setProxied] = useState(false)
    const [error, setError] = useState("")

    function reset() { setEditing(null); setType("A"); setName(""); setContent(""); setTtl("1"); setProxied(false) }
    function handleEdit(record: DnsRecord) {
        setEditing(record); setType(record.type || "A"); setName(record.name || ""); setContent(record.content || "")
        setTtl(String(record.ttl ?? 1)); setProxied(record.proxied || false); setError("")
    }
    function handleSave() {
        if (!zoneId || !name.trim() || !content.trim() || !Number.isInteger(Number(ttl)) || Number(ttl) < 1) {
            setError("Zone, name, content, and a valid TTL are required."); return
        }
        setError("")
        const request = {instanceName, zoneId: editing?.zoneId || zoneId, type, name: name.trim(), content: content.trim(), ttl: Number(ttl), proxied}
        const operation = editing ? update.mutateAsync({...request, recordId: editing.id}) : create.mutateAsync(request)
        operation.then(reset).catch((err: Error) => setError(`Failed to save record: ${err.message}`))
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
    return <div className={cls.Section}>
        <h2>Zones &amp; DNS</h2>
        {!options.length ? <p>No zones available. Add a token to discover zones.</p> : <>
            <div className={cls.Form}><Dropdown label="Zone" options={options} value={[zoneId]} onChange={ids => { setSelected(ids[0] || ""); reset() }}/></div>
            {records.isLoading ? <SkeletonLoader shape="block" width="100%" height="8rem"/> : records.isError
                ? <QueryErrorState message="Failed to load DNS records." onRetry={records.refetch}/>
                : <table className={cls.Table}><thead><tr><th>Type</th><th>Name</th><th>Content</th><th>TTL</th><th>Proxied</th><th>Actions</th></tr></thead>
                    <tbody>{(records.data?.records || []).map(record => <tr key={record.id}>
                        <td>{record.type}</td><td>{record.name}</td><td>{record.content}</td><td>{record.ttl}</td><td>{record.proxied ? "Yes" : "No"}</td>
                        <td><div className={cls.Actions}><Button onClick={() => handleEdit(record)}>Edit</Button><Button variant="danger" onClick={() => handleDelete(record)}>Delete</Button></div></td>
                    </tr>)}</tbody></table>}
            <h3>{editing ? "Edit record" : "Create record"}</h3>
            <div className={cls.Form}>
                <Dropdown label="Type" options={types} value={[type]} onChange={ids => setType(ids[0] || "A")}/>
                <Input label="Name" inputValue={name} onChange={setName}/>
                <Input label="Content" inputValue={content} onChange={setContent}/>
                <Input label="TTL" type="number" inputValue={ttl} onChange={setTtl}/>
                <Checkbox label="Proxied" checked={proxied} onChange={setProxied}/>
                <p>Non-standard ports and S3 should stay unproxied.</p>
                <div className={cls.Actions}><Button variant="primary" onClick={handleSave} disabled={create.isPending || update.isPending}>{editing ? "Save record" : "Create record"}</Button>{editing && <Button onClick={reset}>Cancel</Button>}</div>
            </div>
        </>}
        {error && <p role="alert">{error}</p>}
    </div>
}
