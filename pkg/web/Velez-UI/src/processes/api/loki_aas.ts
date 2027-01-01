import {LokiAPI} from "@/app/api/velez/loki_api.pb"
import type {CreateLokiInstanceRequest} from "@/app/api/velez/loki_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class LokiAasService extends ApiService {
    listInstances() {
        return this.execute((init) => LokiAPI.ListLokiInstances({}, init))
    }

    createInstance(req: CreateLokiInstanceRequest) {
        return this.mutate((init) => LokiAPI.CreateLokiInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => LokiAPI.DropLokiInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => LokiAPI.GetLokiInstanceCredentials({name}, init))
    }
}

export const lokiAasService = new LokiAasService()
