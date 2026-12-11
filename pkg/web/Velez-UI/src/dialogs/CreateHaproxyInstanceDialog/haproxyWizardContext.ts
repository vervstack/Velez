import type {CreateHaproxyInstanceRequest, PgBackend} from "@/app/api/velez/haproxy_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {DEFAULT_BOX, type Box, resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"

export const DEFAULT_PORT = 5432

export interface HaproxyWizardContext {
    name: string
    box: Box
    isPortValid: boolean
    isPortExposed: boolean
    port: string
    isBootstrapping: boolean
    sidecarContainerId?: string
    backends: PgBackend[]
}

export const initialContext: HaproxyWizardContext = {
    name: "",
    box: DEFAULT_BOX,
    isPortValid: true,
    isPortExposed: false,
    port: "",
    isBootstrapping: false,
    backends: [],
}

export function parsePort(port: string): number | undefined {
    return parsePortExposure(port) ?? undefined
}

export function canProceedFromInstance(context: HaproxyWizardContext): boolean {
    const name = context.name.trim()
    const isPortValid = !context.isPortExposed || (context.isPortValid && parsePortExposure(context.port) !== null)

    return Boolean(name && !validateInstanceName(name) && isPortValid)
}

export function createRequest(context: HaproxyWizardContext): CreateHaproxyInstanceRequest {
    return {
        name: context.name.trim(),
        box: resolveBox(context.box),
        port: context.isPortExposed ? parsePortExposure(context.port) ?? undefined : undefined,
        publishPort: context.isPortExposed,
        sidecarContainerId: context.sidecarContainerId,
        backends: context.backends,
    }
}
