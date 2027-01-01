import {ObservabilityAPI} from "@/app/api/velez/observability_api.pb"
import type {SetPostgresMetricsExporterRequest} from "@/app/api/velez/observability_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class PostgresMetricsExporterService extends ApiService {
    serviceObservability(serviceKey: string) {
        return this.execute((init) => ObservabilityAPI.GetServiceObservability({serviceKey}, init))
    }

    setPostgresMetricsExporter(req: SetPostgresMetricsExporterRequest) {
        return this.mutate((init) => ObservabilityAPI.SetPostgresMetricsExporter(req, init))
    }
}

export const postgresMetricsExporterService = new PostgresMetricsExporterService()
