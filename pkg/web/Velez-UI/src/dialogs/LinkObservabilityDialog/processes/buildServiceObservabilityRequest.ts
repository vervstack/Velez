import type {UpdateServiceObservabilityRequest} from "@/processes/api/observability.ts"
import {validateHttpUrl} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"

export type ServiceGrafanaSource = "plugin-default" | "instance" | "external"

export interface ServiceObservabilityFormState {
    serviceName: string
    source: ServiceGrafanaSource
    instanceServiceName: string
    externalUrl: string
    browserUrl: string
    metricsTouched: boolean
    metricsEnabled: boolean
    clearMetrics: boolean
    metricsPort: string
    metricsPath: string
    logScrapeEnabled?: boolean
}

export function validateMetricsPort(value: string): string | undefined {
    const trimmed = value.trim()
    if (!trimmed) return undefined
    if (!/^\d+$/.test(trimmed)) return "Metrics port must be a whole number"
    const port = Number(trimmed)
    if (port < 1 || port > 65535) return "Metrics port must be between 1 and 65535"
    return undefined
}

export function validateMetricsPath(value: string): string | undefined {
    const trimmed = value.trim()
    if (!trimmed) return undefined
    if (!trimmed.startsWith("/") || /\s/.test(trimmed)) return "Metrics path must start with / and contain no spaces"
    return undefined
}

export function validateServiceObservabilityForm(state: ServiceObservabilityFormState): string[] {
    const errors: string[] = []
    if (state.source === "instance" && !state.instanceServiceName.trim()) {
        errors.push("Select a Velez Grafana instance or switch Grafana source")
    }
    if (state.source === "external") {
        const urlError = validateHttpUrl(state.externalUrl, true)
        if (urlError) errors.push(urlError)
    }
    if (state.browserUrl.trim()) {
        const browserError = validateHttpUrl(state.browserUrl, false)
        if (browserError) errors.push(`Browser URL: ${browserError}`)
    }
    if (state.metricsTouched && !state.clearMetrics && state.metricsEnabled) {
        const portError = validateMetricsPort(state.metricsPort)
        if (portError) errors.push(portError)
        const pathError = validateMetricsPath(state.metricsPath)
        if (pathError) errors.push(pathError)
    }
    return errors
}

export function buildServiceObservabilityRequest(state: ServiceObservabilityFormState): UpdateServiceObservabilityRequest {
    const req: UpdateServiceObservabilityRequest = {
        serviceKey: state.serviceName,
    }

    if (state.source === "plugin-default") {
        req.clearGrafanaOverride = true
    } else {
        req.clearGrafanaOverride = false
        req.grafanaLink = state.source === "instance"
            ? {
                source: "instance",
                serviceName: state.instanceServiceName.trim(),
                externalUrl: "",
                browserUrl: state.browserUrl.trim(),
            }
            : {
                source: "external",
                serviceName: "",
                externalUrl: state.externalUrl.trim(),
                browserUrl: state.browserUrl.trim(),
            }
    }

    if (state.clearMetrics) {
        req.clearMetricsOverride = true
    } else if (state.metricsTouched) {
        req.clearMetricsOverride = false
        req.metricsPortEnabled = state.metricsEnabled
        if (state.metricsEnabled) {
            if (state.metricsPort.trim()) req.metricsPort = Number(state.metricsPort.trim())
            req.metricsPath = state.metricsPath.trim() || "/metrics"
        }
    }

    if (state.logScrapeEnabled !== undefined) {
        req.logScrapeEnabled = state.logScrapeEnabled
    }

    return req
}
