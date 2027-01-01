import type {CreateGrafanaInstanceRequest} from "@/app/api/velez/grafana_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"
import {resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

export interface GrafanaFormState {
    name: string
    box: string
    exposePort: boolean
    port: string
    includeLoki: boolean
    includeVictoriaMetrics: boolean
    includeTempo: boolean
    includeAlloy: boolean
}

export function buildCreateGrafanaRequest(form: GrafanaFormState): CreateGrafanaInstanceRequest | null {
    const name = form.name.trim()
    if (!name || validateInstanceName(name)) return null

    const port = form.exposePort ? parsePortExposure(form.port) : undefined
    if (port === null) return null

    return {
        name,
        box: resolveBox(form.box),
        isPortPublished: form.exposePort,
        ...(port !== undefined ? {port} : {}),
        includeLoki: form.includeLoki,
        includeVictoriaMetrics: form.includeVictoriaMetrics,
        includeTempo: form.includeTempo,
        includeAlloy: form.includeAlloy,
    }
}
