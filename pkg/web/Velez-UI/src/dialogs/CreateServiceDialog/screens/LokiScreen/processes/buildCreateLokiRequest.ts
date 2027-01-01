import type {CreateLokiInstanceRequest} from "@/app/api/velez/loki_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"
import {resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

export interface LokiFormState {
    name: string
    box: string
    exposePort: boolean
    port: string
}

export function buildCreateLokiRequest(form: LokiFormState): CreateLokiInstanceRequest | null {
    const name = form.name.trim()
    if (!name || validateInstanceName(name)) return null

    const port = form.exposePort ? parsePortExposure(form.port) : undefined
    if (port === null) return null

    return {
        name,
        box: resolveBox(form.box),
        isPortPublished: form.exposePort,
        ...(port !== undefined ? {port} : {}),
    }
}
