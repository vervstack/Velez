import type {CreateRedisInstanceRequest} from "@/app/api/velez/redis_api.pb"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"
import {resolveBox} from "@/widgets/BoxSelector/processes/boxes.ts"

interface FormState {
    name: string
    environment: string
    box: string
    exposePort: boolean
    port: string
    ownerService: string
}

export function buildCreateRedisRequest(form: FormState): CreateRedisInstanceRequest | null {
    const name = form.name.trim()
    if (!name || validateInstanceName(name)) return null

    const port = form.exposePort ? parsePortExposure(form.port) : undefined
    if (port === null) return null

    const environment = form.environment && form.environment !== "default" ? form.environment : undefined
    return {
        name,
        environment,
        box: resolveBox(form.box),
        isPortPublished: form.exposePort,
        port,
        ownerService: form.ownerService.trim() || undefined,
    }
}
