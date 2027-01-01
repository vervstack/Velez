import {
    ObservabilityAPI,
    ObservabilitySignalState,
} from "@/app/api/velez/observability_api.pb"
import type {
    GetServiceObservabilityRequest,
    PingObservabilityTargetRequest,
    SetPostgresMetricsExporterRequest,
    UpdateObservabilityConfigRequest,
    UpdateServiceObservabilityRequest,
} from "@/app/api/velez/observability_api.pb"
import {GrafanaAPI} from "@/app/api/velez/grafana_api.pb"
import type {CreateGrafanaInstanceRequest} from "@/app/api/velez/grafana_api.pb"
import {LokiAPI} from "@/app/api/velez/loki_api.pb"
import {VictoriaMetricsAPI} from "@/app/api/velez/victoria_metrics_api.pb"
import {TempoAPI} from "@/app/api/velez/tempo_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

export {ObservabilitySignalState}
export type {
    ObservabilityConfig,
    ObservabilitySignal,
    ObservabilityToolLink,
    ObservabilityUrlTemplates,
    LogScrapePolicy,
    PingObservabilityTargetRequest,
    PingObservabilityTargetResponse,
    ServiceObservability,
    UpdateObservabilityConfigRequest,
    UpdateObservabilityConfigResponse,
    UpdateServiceObservabilityRequest,
} from "@/app/api/velez/observability_api.pb"
export type {CreateGrafanaInstanceRequest, GrafanaInstance} from "@/app/api/velez/grafana_api.pb"
export {VervPluginType, VervPluginState} from "@/app/api/velez/control_plane_api.pb"

class ObservabilityService extends ApiService {
    getConfig() {
        return this.execute((init) => ObservabilityAPI.GetObservabilityConfig({}, init))
    }

    updateConfig(req: UpdateObservabilityConfigRequest) {
        return this.mutate((init) => ObservabilityAPI.UpdateObservabilityConfig(req, init))
    }

    pingTarget(req: PingObservabilityTargetRequest) {
        return this.mutate((init) => ObservabilityAPI.PingObservabilityTarget(req, init), 30000)
    }

    getServiceObservability(serviceKey: string) {
        const req: GetServiceObservabilityRequest = {serviceKey}
        return this.execute((init) => ObservabilityAPI.GetServiceObservability(req, init))
    }

    updateServiceObservability(req: UpdateServiceObservabilityRequest) {
        return this.mutate((init) => ObservabilityAPI.UpdateServiceObservability(req, init))
    }

    setPostgresMetricsExporter(req: SetPostgresMetricsExporterRequest) {
        return this.mutate((init) => ObservabilityAPI.SetPostgresMetricsExporter(req, init))
    }

    listGrafanaInstances() {
        return this.execute((init) => GrafanaAPI.ListGrafanaInstances({}, init))
    }

    createGrafanaInstance(req: CreateGrafanaInstanceRequest) {
        return this.mutate((init) => GrafanaAPI.CreateGrafanaInstance(req, init))
    }

    listLokiInstances() {
        return this.execute((init) => LokiAPI.ListLokiInstances({}, init))
    }

    listVictoriaMetricsInstances() {
        return this.execute((init) => VictoriaMetricsAPI.ListVictoriaMetricsInstances({}, init))
    }

    listTempoInstances() {
        return this.execute((init) => TempoAPI.ListTempoInstances({}, init))
    }
}

export const observabilityService = new ObservabilityService()
