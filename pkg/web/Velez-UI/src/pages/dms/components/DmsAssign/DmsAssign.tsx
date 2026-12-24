import {useState} from "react"
import {Checkbox, Dropdown} from "@vervstack/chures"

import cls from "@/pages/dms/DmsServicePage.module.css"
import {AssignDmsDomainMutation, ListDmsZonesQuery} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"

interface Props { instanceName: string }
export default function DmsAssign({instanceName}: Props) {
    const zones = ListDmsZonesQuery(instanceName, true)
    const assign = AssignDmsDomainMutation()
    const [selected, setSelected] = useState("")
    const [name, setName] = useState("")
    const [targetIp, setTargetIp] = useState("")
    const [proxied, setProxied] = useState(false)
    const [error, setError] = useState("")
    const [result, setResult] = useState("")
    const zoneId = selected || zones.data?.zones?.[0]?.id || ""
    function handleAssign() {
        if (!zoneId || !name.trim() || !targetIp.trim()) { setError("Zone, name, and target IP are required."); return }
        setError(""); setResult("")
        assign.mutateAsync({instanceName, zoneId, name: name.trim(), targetIp: targetIp.trim(), proxied})
            .then(response => setResult(`Assigned ${response.record?.name || name} to ${response.record?.content || targetIp}.`))
            .catch((err: Error) => setError(`Failed to assign domain: ${err.message}`))
    }
    if (zones.isLoading) return <SkeletonLoader shape="block" width="100%" height="8rem"/>
    if (zones.isError) return <QueryErrorState message="Failed to load zones." onRetry={zones.refetch}/>
    const options = (zones.data?.zones || []).map(zone => ({id: zone.id || "", name: `${zone.name || ""}${zone.account ? ` (${zone.account})` : ""}`}))
    return <div className={cls.Section}>
        <h2>Assign domain</h2>
        {!options.length ? <p>No zones available. Add a token to discover zones.</p> : <div className={cls.Form}>
            <Dropdown label="Zone" options={options} value={[zoneId]} onChange={ids => setSelected(ids[0] || "")}/>
            <Input label="Name" inputValue={name} onChange={setName}/>
            <p>Use a short label like app or a full name like app.example.com.</p>
            <Input label="Target IP" inputValue={targetIp} onChange={setTargetIp}/>
            <Checkbox label="Proxied" checked={proxied} onChange={setProxied}/>
            <Button variant="primary" onClick={handleAssign} disabled={assign.isPending}>Assign domain</Button>
        </div>}
        {result && <p role="status">{result}</p>}{error && <p role="alert">{error}</p>}
    </div>
}
