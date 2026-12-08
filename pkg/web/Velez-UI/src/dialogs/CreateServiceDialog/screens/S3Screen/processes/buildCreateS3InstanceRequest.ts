import type {CreateS3InstanceRequest} from "@/app/api/velez/s3_api.pb"
import {validateDnsInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"

export const LOCKED_REPLICATION_FACTOR = 1

export interface CreateS3InstanceFormState {
    name: string
    environment: string
    box: string
    isPortExposed: boolean
    port: string
    region: string
    isWebUiEnabled: boolean
}

export function buildCreateS3InstanceRequest(form: CreateS3InstanceFormState): CreateS3InstanceRequest | null {
    const trimmedName = form.name.trim()
    if (!trimmedName || validateDnsInstanceName(trimmedName)) return null

    const port = form.isPortExposed ? parsePortExposure(form.port) : undefined
    if (port === null) return null

    return {
        name: trimmedName,
        environment: form.environment || undefined,
        box: form.box,
        isPortPublished: form.isPortExposed,
        exposeToPort: port,
        replicationFactor: LOCKED_REPLICATION_FACTOR,
        region: form.region.trim() || undefined,
        enableWebUi: form.isWebUiEnabled,
    }
}
