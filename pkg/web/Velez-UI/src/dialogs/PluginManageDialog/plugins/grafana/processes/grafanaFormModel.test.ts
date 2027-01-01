import {describe, expect, it} from "vitest"

import type {ObservabilityConfig} from "@/processes/api/observability.ts"
import {
    buildConfigFromDraft,
    DEFAULT_METRICS_TEMPLATE,
    draftFromConfig,
    formatGrafanaLinkStatus,
    normalizeListEntry,
    removeListItem,
    removeOverride,
    upsertListItem,
    upsertOverride,
    validateHttpUrl,
    validateListEntry,
    validateUrlTemplate,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"

describe("grafanaFormModel", () => {
    it("applies defaults and scrapeByDefault=true when config is undefined", () => {
        const draft = draftFromConfig(undefined)
        expect(draft.metricsDefaultUrl).toBe(DEFAULT_METRICS_TEMPLATE)
        expect(draft.metricsOverrides["service-pgaas"]).toContain("var-service={{service}}")
        expect(draft.scrapeByDefault).toBe(true)
        expect(draft.allow).toEqual([])
        expect(draft.deny).toEqual([])
        expect(draft.grafana.source).toBe("instance")
    })

    it("copies config lists and maps without mutating the source and preserves scrapeByDefault=false", () => {
        const cfg: ObservabilityConfig = {
            logScrape: {scrapeByDefault: false, allow: ["svc_a"], deny: ["svc_b"]},
            metricsTemplates: {defaultUrl: "/d/custom", typeOverrides: {"service-s3": "/d/s3"}},
        }
        const draft = draftFromConfig(cfg)
        expect(draft.scrapeByDefault).toBe(false)
        draft.allow.push("svc_c")
        draft.metricsOverrides["service-redis"] = "/d/redis"
        expect(cfg.logScrape?.allow).toEqual(["svc_a"])
        expect(cfg.metricsTemplates?.typeOverrides).toEqual({"service-s3": "/d/s3"})
    })

    it("builds a complete config preserving untouched fields and normalizing link/list values", () => {
        const draft = draftFromConfig({
            grafanaLink: {source: "external", externalUrl: "https://grafana.example.com", browserUrl: " https://grafana.example.com "},
            tracesLink: {source: "instance", serviceName: "tempo_main", externalUrl: "https://stale.example.com"},
            logsTemplates: {defaultUrl: "/a/grafana-lokiexplore-app/explore?service={{service}}", typeOverrides: {"service-dind": "/explore?ds=loki"}},
            metricsTemplates: {defaultUrl: "/d/metrics?var-service={{service}}", typeOverrides: {"service-couchdb": "/d/couch"}},
            logScrape: {scrapeByDefault: false, allow: [" /allow_one ", "allow_one"], deny: ["/deny_one"]},
        })
        draft.grafana.externalUrl = "https://grafana.example.com/root"
        const cfg = buildConfigFromDraft(draft)

        expect(cfg.grafanaLink).toEqual({
            source: "external",
            serviceName: "",
            externalUrl: "https://grafana.example.com/root",
            browserUrl: "https://grafana.example.com",
        })
        expect(cfg.tracesLink).toEqual({
            source: "instance",
            serviceName: "tempo_main",
            externalUrl: "",
            browserUrl: "",
        })
        expect(cfg.logsTemplates?.defaultUrl).toBe("/a/grafana-lokiexplore-app/explore?service={{service}}")
        expect(cfg.logsTemplates?.typeOverrides).toEqual({"service-dind": "/explore?ds=loki"})
        expect(cfg.metricsTemplates?.typeOverrides).toEqual({"service-couchdb": "/d/couch"})
        expect(cfg.logScrape).toEqual({scrapeByDefault: false, allow: ["allow_one"], deny: ["deny_one"]})
        expect(Object.keys(cfg).sort()).toEqual([
            "grafanaLink",
            "logScrape",
            "logsLink",
            "logsTemplates",
            "metricsLink",
            "metricsTemplates",
            "tracesLink",
            "tracesTemplates",
        ])
    })

    it("clears all target fields when a backend link source is none", () => {
        const draft = draftFromConfig(undefined)
        draft.metrics.serviceName = "vm_old"
        draft.metrics.externalUrl = "https://old-vm.example.com"
        draft.metrics.source = "none"
        expect(buildConfigFromDraft(draft).metricsLink).toEqual({
            source: "",
            serviceName: "",
            externalUrl: "",
            browserUrl: "",
        })
    })

    it("validates URL templates and external URLs", () => {
        expect(validateUrlTemplate("/d/dash?var-service={{service}}")).toBeUndefined()
        expect(validateUrlTemplate("/explore?left=abc")).toBeUndefined()
        expect(validateUrlTemplate("https://other.example.com/d/x")).toBeUndefined()
        expect(validateUrlTemplate("d/dash")).toBeDefined()
        expect(validateUrlTemplate("ftp://example.com/x")).toBeDefined()
        expect(validateUrlTemplate("/d/my dashboard")).toBeDefined()
        expect(validateUrlTemplate("")).toBeDefined()
        expect(validateUrlTemplate("", true)).toBeUndefined()

        expect(validateHttpUrl("https://grafana.example.com")).toBeUndefined()
        expect(validateHttpUrl("javascript:alert(1)")).toBeDefined()
        expect(validateHttpUrl("not a url")).toBeDefined()
        expect(validateHttpUrl("", true)).toBeDefined()
        expect(validateHttpUrl("", false)).toBeUndefined()
    })

    it("manages string lists immutably with leading-slash stripping and deduplication", () => {
        const original = ["svc_a"]
        expect(normalizeListEntry(" /my_container ")).toBe("my_container")
        expect(validateListEntry("   ")).toBeDefined()
        expect(validateListEntry("/")).toBeDefined()
        expect(validateListEntry("two words")).toBeDefined()
        expect(validateListEntry("service_ok")).toBeUndefined()

        const added = upsertListItem(original, "/svc_b")
        expect(added).toEqual(["svc_a", "svc_b"])
        expect(original).toEqual(["svc_a"])
        expect(upsertListItem(["svc_a", "svc_b"], "svc_b")).toEqual(["svc_a", "svc_b"])
        expect(upsertListItem(["svc_a", "svc_b"], "svc_a", "svc_b")).toEqual(["svc_a"])

        const removed = removeListItem(original, "svc_a")
        expect(removed).toEqual([])
        expect(original).toEqual(["svc_a"])
    })

    it("manages template overrides immutably", () => {
        const base = {"service-pgaas": "/d/pg"}
        const added = upsertOverride(base, undefined, "service-s3", " /d/s3 ")
        expect(added).toEqual({"service-pgaas": "/d/pg", "service-s3": "/d/s3"})
        const renamed = upsertOverride(added, "service-s3", "service-redis", "/d/redis")
        expect(renamed).toEqual({"service-pgaas": "/d/pg", "service-redis": "/d/redis"})
        expect(removeOverride(base, "service-pgaas")).toEqual({})
        expect(base).toEqual({"service-pgaas": "/d/pg"})
    })

    it("formats Grafana link status lines", () => {
        expect(formatGrafanaLinkStatus(undefined)).toContain("Not linked yet")
        expect(formatGrafanaLinkStatus({source: "instance", serviceName: "grafana_a"})).toContain("grafana_a")
        expect(formatGrafanaLinkStatus({source: "external", externalUrl: "https://g.example.com"})).toContain("https://g.example.com")
    })
})
