import {DindAPI} from "@/app/api/velez/dind_api.pb"
import type {
    CheckDindPortsRequest,
    GetDindCertificateRequest,
    GetDindClientBundleRequest,
    IssueDindCertificateRequest,
    ListDindContainersRequest,
    SetDindSocketExposureRequest,
    UpdateDindPortsRequest,
    CreateDindRequest,
    CreateDindResponse,
    DropDindRequest,
    ListDindsResponse,
} from "@/app/api/velez/dind_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class DindsService extends ApiService {
    listDindContainers(req: ListDindContainersRequest) {
        return this.execute((initReq) => DindAPI.ListDindContainers(req, initReq))
    }

    getDindCertificate(req: GetDindCertificateRequest) {
        return this.execute((initReq) => DindAPI.GetDindCertificate(req, initReq))
    }

    getDindClientBundle(req: GetDindClientBundleRequest) {
        return this.execute((initReq) => DindAPI.GetDindClientBundle(req, initReq))
    }

    checkDindPorts(req: CheckDindPortsRequest) {
        return this.execute((initReq) => DindAPI.CheckDindPorts(req, initReq))
    }

    issueDindCertificate(req: IssueDindCertificateRequest) {
        return this.mutate((initReq) => DindAPI.IssueDindCertificate(req, initReq))
    }

    updateDindPorts(req: UpdateDindPortsRequest) {
        return this.mutate((initReq) => DindAPI.UpdateDindPorts(req, initReq))
    }

    setDindSocketExposure(req: SetDindSocketExposureRequest) {
        return this.mutate((initReq) => DindAPI.SetDindSocketExposure(req, initReq))
    }

    async listDinds(): Promise<ListDindsResponse> {
        return this.execute((initReq) => DindAPI.ListDinds({}, initReq))
    }

    async createDind(req: CreateDindRequest): Promise<CreateDindResponse> {
        return this.mutate((initReq) => DindAPI.CreateDind(req, initReq))
    }

    async dropDind(name: string): Promise<void> {
        return this.mutate((initReq) => {
            const payload: DropDindRequest = {name}
            return DindAPI.DropDind(payload, initReq).then()
        })
    }
}

export const dindsService = new DindsService()
