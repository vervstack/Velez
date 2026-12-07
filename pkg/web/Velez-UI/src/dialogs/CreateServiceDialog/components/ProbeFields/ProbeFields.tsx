import {Dropdown} from "@vervstack/chures"

import {ProbeType, type Probe} from "@/app/api/velez/velez_common.pb"
import Input from "@/components/base/Input.tsx"
import cls from "@/dialogs/CreateServiceDialog/components/ProbeFields/ProbeFields.module.css"

export interface ProbeForm {
    type: string
    path: string
    status: string
    command: string
    port: string
    interval: string
    timeout: string
    retries: string
}

export const defaultProbe: ProbeForm = {
    type: "", path: "/", status: "200", command: "", port: "80", interval: "5", timeout: "3", retries: "12",
}

export function isProbeValid(value: ProbeForm): boolean {
    if (!value.type) return true
    const numbers = [value.interval, value.timeout, value.retries]
    if (numbers.some((n) => !/^\d+$/.test(n) || Number(n) > 4294967295) || Number(value.interval) < 1) return false
    if (value.type === ProbeType.HTTP) return Boolean(value.path.trim()) && /^\d+$/.test(value.status) && Number(value.status) <= 4294967295
    if (value.type === ProbeType.EXEC) return Boolean(value.command.trim())
    return /^\d+$/.test(value.port) && Number(value.port) >= 1 && Number(value.port) <= 65535
}

export function toProbe(value: ProbeForm): Probe | undefined {
    if (!value.type) return undefined
    const timing = {intervalSecond: Number(value.interval), timeoutSecond: Number(value.timeout), retries: Number(value.retries)}
    if (value.type === ProbeType.HTTP) return {...timing, type: ProbeType.HTTP, httpTarget: {path: value.path, expectedStatus: Number(value.status)}}
    if (value.type === ProbeType.EXEC) return {...timing, type: ProbeType.EXEC, execTarget: {command: value.command}}
    return {...timing, type: ProbeType.TCP, tcpTarget: {port: Number(value.port)}}
}

interface Props {
    title: string
    value: ProbeForm
    onChange(value: ProbeForm): void
}

export default function ProbeFields({title, value, onChange}: Props) {
    function update(key: keyof ProbeForm, field: string) {
        onChange({...value, [key]: field})
    }

    return <details className={cls.Probe}>
        <summary>{title}</summary>
        <Dropdown label="Type" options={[{id: "", name: "None"}, {id: ProbeType.HTTP, name: "HTTP"}, {id: ProbeType.EXEC, name: "Exec"}, {id: ProbeType.TCP, name: "TCP"}]} value={value.type ? [value.type] : []} onChange={(ids) => update("type", ids[0] ?? "")} portal/>
        {value.type === ProbeType.HTTP && <><Input label="Path" inputValue={value.path} onChange={(v) => update("path", v)}/><Input label="Expected status" inputValue={value.status} onChange={(v) => update("status", v)}/></>}
        {value.type === ProbeType.EXEC && <Input label="Command" inputValue={value.command} onChange={(v) => update("command", v)}/>}
        {value.type === ProbeType.TCP && <Input label="Port" inputValue={value.port} onChange={(v) => update("port", v)}/>}
        {value.type && <><Input label="Interval (seconds)" inputValue={value.interval} onChange={(v) => update("interval", v)}/><Input label="Timeout (seconds)" inputValue={value.timeout} onChange={(v) => update("timeout", v)}/><Input label="Retries" inputValue={value.retries} onChange={(v) => update("retries", v)}/>{!isProbeValid(value) && <p>Enter valid probe values.</p>}</>}
    </details>
}
