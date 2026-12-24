import {useState} from "react"
import {Checkbox, Dropdown} from "@vervstack/chures"

import type {DnsRecord} from "@/app/api/velez/dms_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {CreateDmsRecordMutation, UpdateDmsRecordMutation} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"

interface Props { instanceName: string; zoneId: string; record?: DnsRecord | null }
const types = ["A", "AAAA", "CNAME"].map(name => ({id: name, name}))

export default function DmsRecordDialog({instanceName, zoneId, record}: Props) {
    const {CloseDialog} = useDialog()
    const create = CreateDmsRecordMutation()
    const update = UpdateDmsRecordMutation()
    const editing = !!record
    const [type, setType] = useState(record?.type || "A")
    const [name, setName] = useState(record?.name || "")
    const [content, setContent] = useState(record?.content || "")
    const [ttl, setTtl] = useState(String(record?.ttl ?? 1))
    const [proxied, setProxied] = useState(record?.proxied || false)
    const [error, setError] = useState("")

    function handleSave() {
        if (!zoneId || !name.trim() || !content.trim() || !Number.isInteger(Number(ttl)) || Number(ttl) < 1) {
            setError("Zone, name, content, and a valid TTL are required."); return
        }
        setError("")
        const request = {instanceName, zoneId: record?.zoneId || zoneId, type, name: name.trim(), content: content.trim(), ttl: Number(ttl), proxied}
        const operation = record ? update.mutateAsync({...request, recordId: record.id}) : create.mutateAsync(request)
        operation.then(CloseDialog).catch((err: Error) => setError(`Failed to save record: ${err.message}`))
    }

    return <div role="dialog" aria-label={editing ? "Edit record" : "Create record"} style={{width: "32rem", maxWidth: "90vw"}}>
        <DialogShell title={editing ? "Edit record" : "Create record"} onClose={CloseDialog}>
            <div style={{display: "flex", flexDirection: "column", gap: "1rem", paddingTop: "0.5rem"}}>
                <Dropdown label="Type" options={types} value={[type]} onChange={ids => setType(ids[0] || "A")}/>
                <Input label="Name" inputValue={name} onChange={setName}/>
                <Input label="Content" inputValue={content} onChange={setContent}/>
                <Input label="TTL" type="number" inputValue={ttl} onChange={setTtl}/>
                <Checkbox label="Proxied" checked={proxied} onChange={setProxied}/>
                <p>Non-standard ports and S3 should stay unproxied.</p>
                {error && <p role="alert">{error}</p>}
                <Button variant="primary" onClick={handleSave} disabled={create.isPending || update.isPending}>{editing ? "Save record" : "Create record"}</Button>
            </div>
        </DialogShell>
    </div>
}
