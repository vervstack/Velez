import type {CouchdbBackend, CreateHaproxyInstanceRequest, PgBackend} from "@/app/api/velez/haproxy_api.pb"
import {HaproxyEngine} from "@/app/api/velez/haproxy_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {DEFAULT_BOX, type Box, resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"

export const DEFAULT_PORT = 5432
export const COUCHDB_DEFAULT_PORT = 5984

export interface HaproxyWizardContext {
    name: string
    box: Box
    isPortValid: boolean
    isPortExposed: boolean
    port: string
    isBootstrapping: boolean
    sidecarContainerId?: string
    engine: HaproxyEngine
    backends: PgBackend[]
    couchdbBackends: CouchdbBackend[]
}

export const initialContext: HaproxyWizardContext = {
    name: "",
    box: DEFAULT_BOX,
    isPortValid: true,
    isPortExposed: false,
    port: "",
    isBootstrapping: false,
    engine: HaproxyEngine.HAPROXY_ENGINE_POSTGRES,
    backends: [],
    couchdbBackends: [],
}

export function parsePort(port: string): number | undefined {
    return parsePortExposure(port) ?? undefined
}

export function isCouchdbEngine(engine: HaproxyEngine): boolean {
    return engine === HaproxyEngine.HAPROXY_ENGINE_COUCHDB
}

export function canProceedFromInstance(context: HaproxyWizardContext): boolean {
    const name = context.name.trim()
    const isPortValid = !context.isPortExposed || (context.isPortValid && parsePortExposure(context.port) !== null)

    return Boolean(name && !validateInstanceName(name) && isPortValid)
}

export function canProceedFromBackends(context: HaproxyWizardContext): boolean {
    if (isCouchdbEngine(context.engine)) return context.couchdbBackends.length > 0

    return true
}

export function createRequest(context: HaproxyWizardContext): CreateHaproxyInstanceRequest {
    const base = {
        name: context.name.trim(),
        box: resolveBox(context.box),
        port: context.isPortExposed ? parsePortExposure(context.port) ?? undefined : undefined,
        publishPort: context.isPortExposed,
        sidecarContainerId: context.sidecarContainerId,
    }

    if (isCouchdbEngine(context.engine)) {
        return {
            ...base,
            engine: HaproxyEngine.HAPROXY_ENGINE_COUCHDB,
            couchdbBackends: context.couchdbBackends,
        }
    }

    return {...base, backends: context.backends}
}
