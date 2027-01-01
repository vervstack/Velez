import {VictoriaMetricsAPI} from "@/app/api/velez/victoria_metrics_api.pb"
import type {CreateVictoriaMetricsInstanceRequest} from "@/app/api/velez/victoria_metrics_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class VictoriaMetricsAasService extends ApiService {
    listInstances() {
        return this.execute((init) => VictoriaMetricsAPI.ListVictoriaMetricsInstances({}, init))
    }

    createInstance(req: CreateVictoriaMetricsInstanceRequest) {
        return this.mutate((init) => VictoriaMetricsAPI.CreateVictoriaMetricsInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => VictoriaMetricsAPI.DropVictoriaMetricsInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => VictoriaMetricsAPI.GetVictoriaMetricsInstanceCredentials({name}, init))
    }
}

export const victoriaMetricsAasService = new VictoriaMetricsAasService()
