import type {CreatePgInstanceRequest} from "@/app/api/velez"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"
import {resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

interface CreatePgInstanceFormState {
    name: string
    environment: string
    box: string
    exposePort: boolean
    port: string
    ownerService: string
}

export function buildCreatePgInstanceRequest(form: CreatePgInstanceFormState): CreatePgInstanceRequest | null {
    const trimmedName = form.name.trim()
    if (!trimmedName || validateInstanceName(trimmedName)) return null

    const port = form.exposePort ? parsePortExposure(form.port) : undefined
    if (port === null) return null

    return {
        name: trimmedName,
        environment: form.environment || undefined,
        box: resolveBox(form.box),
        isPortPublished: form.exposePort,
        exposeToPort: port,
        ownerService: form.ownerService || undefined,
    }
}
