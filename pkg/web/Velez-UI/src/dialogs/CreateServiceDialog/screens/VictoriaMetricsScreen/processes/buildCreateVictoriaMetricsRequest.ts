import type {CreateVictoriaMetricsInstanceRequest} from "@/app/api/velez/victoria_metrics_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"
import {resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

export interface VictoriaMetricsFormState {
    name: string
    box: string
    exposePort: boolean
    port: string
}

export function buildCreateVictoriaMetricsRequest(
    form: VictoriaMetricsFormState,
): CreateVictoriaMetricsInstanceRequest | null {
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
