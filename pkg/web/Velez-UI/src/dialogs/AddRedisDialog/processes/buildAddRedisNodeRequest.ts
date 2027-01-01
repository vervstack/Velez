import type {AddRedisNodeRequest} from "@/app/api/velez/redis_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"
import {resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

export interface AddRedisFormState {
    name: string
    box: string
    exposePort: boolean
    port: string
    sourceEndpoint: string
    sourcePassword: string
    replicaAnnounceHost: string
    replicaAnnouncePort: string
}

function validHostPort(value: string): boolean {
    const trimmed = value.trim()
    const sep = trimmed.lastIndexOf(":")
    if (sep <= 0 || sep === trimmed.length - 1) return false
    const port = Number(trimmed.slice(sep + 1))
    return Number.isInteger(port) && port >= 1 && port <= 65535
}

function optionalPort(value: string): number | undefined | null {
    const trimmed = value.trim()
    if (!trimmed) return undefined
    const parsed = Number(trimmed)
    if (!Number.isInteger(parsed) || parsed < 1 || parsed > 65535) return null
    return parsed
}

export function buildAddRedisNodeRequest(form: AddRedisFormState, targetName: string): AddRedisNodeRequest | null {
    const name = form.name.trim()
    if (!targetName.trim() || !name || validateInstanceName(name)) return null

    const port = form.exposePort ? parsePortExposure(form.port) : undefined
    if (port === null) return null

    const sourceEndpoint = form.sourceEndpoint.trim()
    if (sourceEndpoint && !validHostPort(sourceEndpoint)) return null

    const announcePort = optionalPort(form.replicaAnnouncePort)
    if (announcePort === null) return null

    return {
        name,
        targetName: targetName.trim(),
        box: resolveBox(form.box),
        isPortPublished: form.exposePort,
        port,
        sourceMasterEndpoint: sourceEndpoint || undefined,
        sourcePassword: form.sourcePassword || undefined,
        replicaAnnounceHost: form.replicaAnnounceHost.trim() || undefined,
        replicaAnnouncePort: announcePort,
    }
}
