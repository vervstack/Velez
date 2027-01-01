import type {AddClickhouseNodeRequest} from "@/app/api/velez/clickhouse_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"

export interface BuildAddClickhouseNodeForm {
    name: string
    role: string
    box: string
    exposePort: boolean
    port: string
    reachableHost: string
    raftReachableHost: string
    nativePort: string
    interserverPort: string
    raftPort: string
}

export function buildAddClickhouseNodeRequest(
    targetName: string, form: BuildAddClickhouseNodeForm,
): AddClickhouseNodeRequest | null {
    const name = form.name.trim()
    if (!name || validateInstanceName(name)) return null

    const role = form.role === "shard" ? "shard" : "replica"
    const hostPort = form.exposePort && form.port.trim() ? parsePort(form.port) : undefined
    if (form.exposePort && form.port.trim() && hostPort === undefined) return null

    const nativePort = parseOptional(form.nativePort)
    const interserverPort = parseOptional(form.interserverPort)
    const raftPort = parseOptional(form.raftPort)
    if (nativePort === null || interserverPort === null || raftPort === null) return null

    const reachableHost = form.reachableHost.trim()
    const raftHost = form.raftReachableHost.trim()

    return {
        targetName,
        name,
        role,
        ...(form.box ? {box: form.box} : {}),
        isPortPublished: form.exposePort,
        ...(hostPort !== undefined ? {port: hostPort} : {}),
        ...(reachableHost ? {reachableHost} : {}),
        ...(raftHost ? {raftReachableHost: raftHost} : {}),
        ...(nativePort !== undefined ? {nativePort} : {}),
        ...(interserverPort !== undefined ? {interserverPort} : {}),
        ...(raftPort !== undefined ? {raftPort} : {}),
    }
}

function parseOptional(raw: string): number | undefined | null {
    if (!raw.trim()) return undefined
    return parsePort(raw) ?? null
}

function parsePort(raw: string): number | undefined {
    const value = Number(raw.trim())
    if (!Number.isInteger(value) || value < 1 || value > 65535) return undefined
    return value
}
