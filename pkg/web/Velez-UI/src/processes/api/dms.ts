import {DmsAPI} from "@/app/api/velez/dms_api.pb"
import type {
    ListDmsInstancesRequest,
    CreateDmsInstanceRequest,
    GetDmsInstanceRequest,
    DropDmsInstanceRequest,
    AddDmsTokenRequest,
    PingDmsTokenRequest,
    ListDmsTokensRequest,
    DeleteDmsTokenRequest,
    GetDmsTokenCredentialsRequest,
    ListDmsZonesRequest,
    ListDmsRecordsRequest,
    CreateDmsRecordRequest,
    UpdateDmsRecordRequest,
    DeleteDmsRecordRequest,
    AssignDmsDomainRequest,
} from "@/app/api/velez/dms_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

const TASK_TIMEOUT_MS = 65_000

class DmsService extends ApiService {
    listDmsInstances(req: ListDmsInstancesRequest) {
        return this.execute((initReq) => DmsAPI.ListDmsInstances(req, initReq))
    }

    createDmsInstance(req: CreateDmsInstanceRequest) {
        return this.mutate((initReq) => DmsAPI.CreateDmsInstance(req, initReq), TASK_TIMEOUT_MS)
    }

    getDmsInstance(req: GetDmsInstanceRequest) {
        return this.execute((initReq) => DmsAPI.GetDmsInstance(req, initReq))
    }

    dropDmsInstance(req: DropDmsInstanceRequest) {
        return this.mutate((initReq) => DmsAPI.DropDmsInstance(req, initReq), TASK_TIMEOUT_MS)
    }

    addDmsToken(req: AddDmsTokenRequest) {
        return this.mutate((initReq) => DmsAPI.AddDmsToken(req, initReq))
    }

    pingDmsToken(req: PingDmsTokenRequest) {
        return this.mutate((initReq) => DmsAPI.PingDmsToken(req, initReq))
    }

    listDmsTokens(req: ListDmsTokensRequest) {
        return this.execute((initReq) => DmsAPI.ListDmsTokens(req, initReq))
    }

    deleteDmsToken(req: DeleteDmsTokenRequest) {
        return this.mutate((initReq) => DmsAPI.DeleteDmsToken(req, initReq))
    }

    getDmsTokenCredentials(req: GetDmsTokenCredentialsRequest) {
        return this.execute((initReq) => DmsAPI.GetDmsTokenCredentials(req, initReq))
    }

    listDmsZones(req: ListDmsZonesRequest) {
        return this.execute((initReq) => DmsAPI.ListDmsZones(req, initReq))
    }

    listDmsRecords(req: ListDmsRecordsRequest) {
        return this.execute((initReq) => DmsAPI.ListDmsRecords(req, initReq))
    }

    createDmsRecord(req: CreateDmsRecordRequest) {
        return this.mutate((initReq) => DmsAPI.CreateDmsRecord(req, initReq))
    }

    updateDmsRecord(req: UpdateDmsRecordRequest) {
        return this.mutate((initReq) => DmsAPI.UpdateDmsRecord(req, initReq))
    }

    deleteDmsRecord(req: DeleteDmsRecordRequest) {
        return this.mutate((initReq) => DmsAPI.DeleteDmsRecord(req, initReq))
    }

    assignDmsDomain(req: AssignDmsDomainRequest) {
        return this.mutate((initReq) => DmsAPI.AssignDmsDomain(req, initReq))
    }

}

export const dmsService = new DmsService()
