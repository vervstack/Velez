import {describe, expect, it} from "vitest"

import {
    buildServiceObservabilityRequest,
    validateServiceObservabilityForm,
} from "@/dialogs/LinkObservabilityDialog/processes/buildServiceObservabilityRequest.ts"
import type {ServiceObservabilityFormState} from "@/dialogs/LinkObservabilityDialog/processes/buildServiceObservabilityRequest.ts"

function baseState(overrides: Partial<ServiceObservabilityFormState> = {}): ServiceObservabilityFormState {
    return {
        serviceName: "pgaas_main",
        source: "plugin-default",
        instanceServiceName: "grafana_main",
        externalUrl: "https://grafana.example.com",
        browserUrl: "",
        metricsTouched: false,
        metricsEnabled: false,
        clearMetrics: false,
        metricsPort: "9100",
        metricsPath: "/metrics",
        logScrapeEnabled: undefined,
        ...overrides,
    }
}

describe("buildServiceObservabilityRequest", () => {
    it("sends clearGrafanaOverride and omits untouched toggles when using plugin default", () => {
        expect(buildServiceObservabilityRequest(baseState())).toEqual({
            serviceKey: "pgaas_main",
            clearGrafanaOverride: true,
        })
    })

    it("builds instance and external grafanaLink payloads with browserUrl trimmed", () => {
        expect(buildServiceObservabilityRequest(baseState({source: "instance", browserUrl: " https://g.example.com "}))).toEqual({
            serviceKey: "pgaas_main",
            clearGrafanaOverride: false,
            grafanaLink: {source: "instance", serviceName: "grafana_main", externalUrl: "", browserUrl: "https://g.example.com"},
        })

        expect(buildServiceObservabilityRequest(baseState({source: "external", externalUrl: " https://ext.example.com "}))).toEqual({
            serviceKey: "pgaas_main",
            clearGrafanaOverride: false,
            grafanaLink: {source: "external", serviceName: "", externalUrl: "https://ext.example.com", browserUrl: ""},
        })
    })

    it("sends metricsPortEnabled/port/path only when touched and supports clearMetricsOverride", () => {
        expect(buildServiceObservabilityRequest(baseState({
            metricsTouched: true,
            metricsEnabled: true,
            metricsPort: "9100",
            metricsPath: "",
        }))).toMatchObject({
            clearMetricsOverride: false,
            metricsPortEnabled: true,
            metricsPort: 9100,
            metricsPath: "/metrics",
        })

        const cleared = buildServiceObservabilityRequest(baseState({clearMetrics: true, metricsTouched: true}))
        expect(cleared).toEqual({serviceKey: "pgaas_main", clearGrafanaOverride: true, clearMetricsOverride: true})
        expect(cleared.metricsPortEnabled).toBeUndefined()

        const disabled = buildServiceObservabilityRequest(baseState({metricsTouched: true, metricsEnabled: false}))
        expect(disabled.metricsPortEnabled).toBe(false)
        expect(disabled.metricsPort).toBeUndefined()
    })

    it("omits blank metricsPort so backend auto-detects first exposed TCP port", () => {
        const req = buildServiceObservabilityRequest(baseState({
            metricsTouched: true,
            metricsEnabled: true,
            metricsPort: " ",
        }))
        expect(req.metricsPortEnabled).toBe(true)
        expect(req.metricsPort).toBeUndefined()
        expect(validateServiceObservabilityForm(baseState({
            metricsTouched: true,
            metricsEnabled: true,
            metricsPort: "",
        }))).toEqual([])
    })

    it("includes logScrapeEnabled=false explicitly and validates ports and URLs", () => {
        const withLog = buildServiceObservabilityRequest(baseState({logScrapeEnabled: false}))
        expect(withLog.logScrapeEnabled).toBe(false)

        expect(validateServiceObservabilityForm(baseState({source: "external", externalUrl: "ftp://bad"}))).not.toEqual([])
        expect(validateServiceObservabilityForm(baseState({source: "instance", instanceServiceName: " "}))).not.toEqual([])
        expect(validateServiceObservabilityForm(baseState({metricsTouched: true, metricsEnabled: true, metricsPort: "70000"}))).not.toEqual([])
        expect(validateServiceObservabilityForm(baseState({
            metricsTouched: true,
            metricsEnabled: true,
            metricsPort: "9187",
            metricsPath: "metrics",
        }))).not.toEqual([])
        expect(validateServiceObservabilityForm(baseState({browserUrl: "not-a-url"}))).not.toEqual([])
        expect(validateServiceObservabilityForm(baseState())).toEqual([])
    })
})
