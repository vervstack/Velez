import {GrafanaAPI} from "@/app/api/velez/grafana_api.pb"
import type {CreateGrafanaInstanceRequest} from "@/app/api/velez/grafana_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class GrafanaAasService extends ApiService {
    listInstances() {
        return this.execute((init) => GrafanaAPI.ListGrafanaInstances({}, init))
    }

    createInstance(req: CreateGrafanaInstanceRequest) {
        return this.mutate((init) => GrafanaAPI.CreateGrafanaInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => GrafanaAPI.DropGrafanaInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => GrafanaAPI.GetGrafanaInstanceCredentials({name}, init))
    }
}

export const grafanaAasService = new GrafanaAasService()
