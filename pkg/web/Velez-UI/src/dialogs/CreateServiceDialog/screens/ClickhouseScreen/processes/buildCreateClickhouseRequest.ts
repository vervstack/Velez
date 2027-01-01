import type {CreateClickhouseInstanceRequest} from "@/app/api/velez/clickhouse_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"

export interface BuildCreateClickhouseForm {
    name: string
    environment: string
    box: string
    adminUsername: string
    exposePort: boolean
    port: string
    ownerService: string
}

export function parseOptionalPort(raw: string): number | undefined {
    const trimmed = raw.trim()
    if (!trimmed) return undefined

    const value = Number(trimmed)
    if (!Number.isInteger(value) || value < 1 || value > 65535) return undefined

    return value
}

export function buildCreateClickhouseRequest(form: BuildCreateClickhouseForm): CreateClickhouseInstanceRequest | null {
    const name = form.name.trim()
    if (!name || validateInstanceName(name)) return null

    let hostPort: number | undefined
    if (form.exposePort && form.port.trim()) {
        hostPort = parseOptionalPort(form.port)
        if (hostPort === undefined) return null
    }

    return {
        name,
        ...(form.environment.trim() ? {environment: form.environment.trim()} : {}),
        ...(form.box ? {box: form.box} : {}),
        adminUsername: form.adminUsername.trim() || "default",
        isPortPublished: form.exposePort,
        ...(hostPort !== undefined ? {port: hostPort} : {}),
        ...(form.ownerService.trim() ? {ownerService: form.ownerService.trim()} : {}),
    }
}
