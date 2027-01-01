import {TempoAPI} from "@/app/api/velez/tempo_api.pb"
import type {CreateTempoInstanceRequest} from "@/app/api/velez/tempo_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class TempoAasService extends ApiService {
    listInstances() {
        return this.execute((init) => TempoAPI.ListTempoInstances({}, init))
    }

    createInstance(req: CreateTempoInstanceRequest) {
        return this.mutate((init) => TempoAPI.CreateTempoInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => TempoAPI.DropTempoInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => TempoAPI.GetTempoInstanceCredentials({name}, init))
    }
}

export const tempoAasService = new TempoAasService()
