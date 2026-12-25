import {HaproxyAPI} from "@/app/api/velez/haproxy_api.pb"
import type {
    BootstrapVcnSidecarRequest,
    CreateHaproxyInstanceRequest,
    DropHaproxyInstanceRequest,
    SelectHaproxyMasterRequest,
    ValidateCouchdbBackendRequest,
    ValidatePgBackendRequest,
} from "@/app/api/velez/haproxy_api.pb"
import {type Port, PortProtocol} from "@/app/api/velez/velez_common.pb"
import {ApiService} from "@/processes/ApiService.ts"

export {CouchdbBackendRole, HaproxyEngine, PgBackendRole} from "@/app/api/velez/haproxy_api.pb"

export function createVcnSidecarPorts(isExposed: boolean, publishedPort?: number): Port[] {
    if (!isExposed) return []

    return [{
        servicePortNumber: publishedPort ?? 0,
        exposedTo: publishedPort,
        protocol: PortProtocol.tcp,
    }]
}

class HaproxyService extends ApiService {
    listHaproxyInstances() {
        return this.execute((initReq) => HaproxyAPI.ListHaproxyInstances({}, initReq))
    }

    createHaproxyInstance(req: CreateHaproxyInstanceRequest) {
        return this.mutate((initReq) => HaproxyAPI.CreateHaproxyInstance(req, initReq))
    }

    bootstrapVcnSidecar(req: BootstrapVcnSidecarRequest, isExposed: boolean, publishedPort?: number) {
        const ports = createVcnSidecarPorts(isExposed, publishedPort)
        return this.mutate((initReq) => HaproxyAPI.BootstrapVcnSidecar({...req, ports}, initReq))
    }

    validatePgBackend(req: ValidatePgBackendRequest) {
        return this.mutate((initReq) => HaproxyAPI.ValidatePgBackend(req, initReq), 95_000)
    }

    validateCouchdbBackend(req: ValidateCouchdbBackendRequest) {
        return this.mutate((initReq) => HaproxyAPI.ValidateCouchdbBackend(req, initReq), 95_000)
    }

    dropHaproxyInstance(name: string) {
        const req: DropHaproxyInstanceRequest = {name}
        return this.mutate((initReq) => HaproxyAPI.DropHaproxyInstance(req, initReq))
    }

    selectHaproxyMaster(req: SelectHaproxyMasterRequest) {
        return this.mutate((initReq) => HaproxyAPI.SelectHaproxyMaster(req, initReq))
    }
}

export const haproxyService = new HaproxyService()
