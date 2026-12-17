import type {CreateCouchdbInstanceRequest} from "@/app/api/velez/couchdb_api.pb"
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
    adminUsername: string
}

export function buildCreateCouchdbRequest(form: FormState): CreateCouchdbInstanceRequest | null {
    const name = form.name.trim()
    const adminUsername = form.adminUsername.trim()
    if (!name || validateInstanceName(name) || !adminUsername) return null
    const port = form.exposePort ? parsePortExposure(form.port) : undefined
    if (port === null) return null
    return {name, adminUsername, environment: form.environment || undefined, box: resolveBox(form.box),
        isPortPublished: form.exposePort, port, ownerService: form.ownerService || undefined}
}
