import type {
    LogScrapePolicy,
    ObservabilityConfig,
    ObservabilityToolLink,
    ObservabilityUrlTemplates,
} from "@/processes/api/observability.ts"

export type ToolLinkSource = "none" | "instance" | "external"

export interface ToolLinkDraft {
    source: ToolLinkSource
    serviceName: string
    externalUrl: string
    browserUrl: string
}

export interface GrafanaFormDraft {
    grafana: ToolLinkDraft
    metrics: ToolLinkDraft
    logs: ToolLinkDraft
    traces: ToolLinkDraft
    metricsDefaultUrl: string
    metricsOverrides: Record<string, string>
    logsDefaultUrl: string
    logsOverrides: Record<string, string>
    tracesDefaultUrl: string
    tracesOverrides: Record<string, string>
    scrapeByDefault: boolean
    allow: string[]
    deny: string[]
}

export const LABEL_SERVICE_PGAAS = "service-pgaas"
export const DEFAULT_METRICS_TEMPLATE = "/d/velez-service-overview/velez-service-overview?var-service={{service}}"
export const DEFAULT_PG_METRICS_TEMPLATE = "/d/velez-postgres/velez-postgres?var-service={{service}}"
export const DEFAULT_LOGS_TEMPLATE = "/explore"
export const DEFAULT_TRACES_TEMPLATE = "/explore"

export const SERVICE_TYPE_LABELS: Record<string, string> = {
    "service-pgaas": "Postgres",
    "service-app": "Generic app",
    "service-s3": "S3",
    "service-couchdb": "CouchDB",
    "service-clickhouse": "ClickHouse",
    "service-redis": "Redis",
    "service-kafka": "Kafka",
    "service-registry": "Registry",
    "service-haproxy": "HAProxy",
    "service-webserver": "WebServer",
    "service-dind": "Docker daemons",
    "service-runner-gitlab": "GitLab runner",
    "service-runner-github": "GitHub runner",
}

export const SERVICE_TYPE_OPTIONS = Object.entries(SERVICE_TYPE_LABELS).map(([id, name]) => ({id, name}))

export function serviceTypeLabel(typeKey: string): string {
    return SERVICE_TYPE_LABELS[typeKey] ?? typeKey
}

export function formatGrafanaLinkStatus(link?: {
    source?: string
    serviceName?: string
    externalUrl?: string
    browserUrl?: string
}): string {
    if (link?.source === "instance" && link.serviceName) {
        const browserSuffix = link.browserUrl ? ` (browser: ${link.browserUrl})` : ""
        return `Linked to Velez Grafana instance: ${link.serviceName}${browserSuffix}`
    }
    if (link?.source === "external" && link.externalUrl) {
        const browserSuffix = link.browserUrl ? ` (browser: ${link.browserUrl})` : ""
        return `Linked to external Grafana: ${link.externalUrl}${browserSuffix}`
    }
    return "Not linked yet — pick a Velez Grafana below or enter an external URL, then Save settings."
}

function linkDraftFromLink(link?: ObservabilityToolLink, allowNone = true): ToolLinkDraft {
    const serviceName = link?.serviceName ?? ""
    const externalUrl = link?.externalUrl ?? ""
    const browserUrl = link?.browserUrl ?? ""
    let source: ToolLinkSource = allowNone ? "none" : "instance"

    if (link?.source === "instance" || link?.source === "external") {
        source = link.source
    } else if (serviceName) {
        source = "instance"
    } else if (externalUrl) {
        source = "external"
    }

    return {source, serviceName, externalUrl, browserUrl}
}

export function buildToolLink(draft: ToolLinkDraft): ObservabilityToolLink {
    const browserUrl = draft.browserUrl.trim()
    if (draft.source === "instance") {
        return {
            source: "instance",
            serviceName: draft.serviceName.trim(),
            externalUrl: "",
            browserUrl,
        }
    }
    if (draft.source === "external") {
        return {
            source: "external",
            serviceName: "",
            externalUrl: draft.externalUrl.trim(),
            browserUrl,
        }
    }
    return {source: "", serviceName: "", externalUrl: "", browserUrl: ""}
}

export function draftFromConfig(cfg?: ObservabilityConfig): GrafanaFormDraft {
    const defaultScrape: LogScrapePolicy | undefined = cfg?.logScrape
    return {
        grafana: linkDraftFromLink(cfg?.grafanaLink, false),
        metrics: linkDraftFromLink(cfg?.metricsLink),
        logs: linkDraftFromLink(cfg?.logsLink),
        traces: linkDraftFromLink(cfg?.tracesLink),
        metricsDefaultUrl: cfg?.metricsTemplates?.defaultUrl ?? (cfg ? "" : DEFAULT_METRICS_TEMPLATE),
        metricsOverrides: {
            ...(cfg?.metricsTemplates?.typeOverrides ?? (cfg ? {} : {[LABEL_SERVICE_PGAAS]: DEFAULT_PG_METRICS_TEMPLATE})),
        },
        logsDefaultUrl: cfg?.logsTemplates?.defaultUrl ?? (cfg ? "" : DEFAULT_LOGS_TEMPLATE),
        logsOverrides: {...(cfg?.logsTemplates?.typeOverrides ?? {})},
        tracesDefaultUrl: cfg?.tracesTemplates?.defaultUrl ?? (cfg ? "" : DEFAULT_TRACES_TEMPLATE),
        tracesOverrides: {...(cfg?.tracesTemplates?.typeOverrides ?? {})},
        scrapeByDefault: defaultScrape?.scrapeByDefault !== false,
        allow: [...(defaultScrape?.allow ?? [])],
        deny: [...(defaultScrape?.deny ?? [])],
    }
}

export function buildConfigFromDraft(draft: GrafanaFormDraft): ObservabilityConfig {
    const metricsTemplates: ObservabilityUrlTemplates = {
        defaultUrl: draft.metricsDefaultUrl.trim(),
        typeOverrides: {...draft.metricsOverrides},
    }
    const logsTemplates: ObservabilityUrlTemplates = {
        defaultUrl: draft.logsDefaultUrl.trim(),
        typeOverrides: {...draft.logsOverrides},
    }
    const tracesTemplates: ObservabilityUrlTemplates = {
        defaultUrl: draft.tracesDefaultUrl.trim(),
        typeOverrides: {...draft.tracesOverrides},
    }
    const logScrape: LogScrapePolicy = {
        scrapeByDefault: draft.scrapeByDefault,
        allow: dedupeNormalizedList(draft.allow),
        deny: dedupeNormalizedList(draft.deny),
    }
    return {
        grafanaLink: buildToolLink(draft.grafana),
        metricsLink: buildToolLink(draft.metrics),
        tracesLink: buildToolLink(draft.traces),
        logsLink: buildToolLink(draft.logs),
        metricsTemplates,
        logsTemplates,
        tracesTemplates,
        logScrape,
    }
}

export function validateHttpUrl(value: string, required = true): string | undefined {
    const trimmed = value.trim()
    if (!trimmed) return required ? "URL is required" : undefined
    if (/\s/.test(trimmed)) return "URL must not contain spaces"
    try {
        const parsed = new URL(trimmed)
        if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
            return "URL must start with http:// or https://"
        }
        return undefined
    } catch {
        return "Enter a valid http:// or https:// URL"
    }
}

export function validateUrlTemplate(value: string, allowEmpty = false): string | undefined {
    const trimmed = value.trim()
    if (!trimmed) return allowEmpty ? undefined : "URL template is required"
    if (/\s/.test(trimmed)) return "URL template must not contain spaces"
    if (trimmed.startsWith("/")) return undefined
    if (trimmed.startsWith("http://") || trimmed.startsWith("https://")) return validateHttpUrl(trimmed, false)
    return "URL template must start with / or an http(s):// URL"
}

export function validateToolLinkDraft(draft: ToolLinkDraft, label: string): string | undefined {
    if (draft.source !== "none") {
        if (draft.source === "instance" && !draft.serviceName.trim()) {
            return `Select a ${label} instance or switch to External URL`
        }
        if (draft.source === "external") {
            const urlErr = validateHttpUrl(draft.externalUrl, true)
            if (urlErr) return urlErr
        }
    }
    if (draft.browserUrl.trim()) return validateHttpUrl(draft.browserUrl, false)
    return undefined
}

export function validateGrafanaFormDraft(draft: GrafanaFormDraft): string[] {
    const errors: string[] = []
    const linkLabels: [ToolLinkDraft, string][] = [
        [draft.grafana, "Grafana"],
        [draft.metrics, "VictoriaMetrics"],
        [draft.logs, "Loki"],
        [draft.traces, "Tempo"],
    ]
    for (const [link, label] of linkLabels) {
        const err = validateToolLinkDraft(link, label)
        if (err) errors.push(`${label}: ${err}`)
    }
    const metricsErr = validateUrlTemplate(draft.metricsDefaultUrl, true)
    if (metricsErr) errors.push(`Default metrics URL: ${metricsErr}`)
    const logsErr = validateUrlTemplate(draft.logsDefaultUrl, true)
    if (logsErr) errors.push(`Logs drilldown URL: ${logsErr}`)
    const tracesErr = validateUrlTemplate(draft.tracesDefaultUrl, true)
    if (tracesErr) errors.push(`Traces URL: ${tracesErr}`)
    for (const [group, map] of [
        ["Metrics", draft.metricsOverrides],
        ["Logs", draft.logsOverrides],
        ["Traces", draft.tracesOverrides],
    ] as [string, Record<string, string>][]) {
        for (const url of Object.values(map)) {
            const overrideErr = validateUrlTemplate(url)
            if (overrideErr) errors.push(`${group} override: ${overrideErr}`)
        }
    }
    return errors
}

export function normalizeListEntry(raw: string): string {
    return raw.trim().replace(/^\/+/, "")
}

export function validateListEntry(raw: string): string | undefined {
    const normalized = normalizeListEntry(raw)
    if (!normalized) return "Service or container name is required"
    if (/\s/.test(normalized)) return "Name must not contain spaces"
    if (normalized.length > 128) return "Name must be at most 128 characters"
    return undefined
}

function dedupeNormalizedList(list: readonly string[]): string[] {
    const result: string[] = []
    for (const item of list) {
        const normalized = normalizeListEntry(item)
        if (normalized && !result.includes(normalized)) result.push(normalized)
    }
    return result
}

export function upsertListItem(list: readonly string[], raw: string, previous?: string): string[] {
    const normalized = normalizeListEntry(raw)
    if (previous === undefined) {
        return dedupeNormalizedList([...list, normalized])
    }
    return dedupeNormalizedList(list.map((item) => (item === previous ? normalized : item)))
}

export function removeListItem(list: readonly string[], value: string): string[] {
    return list.filter((item) => item !== value)
}

export function upsertOverride(
    overrides: Record<string, string>,
    oldKey: string | undefined,
    newKey: string,
    url: string,
): Record<string, string> {
    const next: Record<string, string> = {}
    for (const [key, value] of Object.entries(overrides)) {
        if (key !== oldKey) next[key] = value
    }
    next[newKey] = url.trim()
    return next
}

export function removeOverride(overrides: Record<string, string>, key: string): Record<string, string> {
    const next: Record<string, string> = {}
    for (const [existingKey, value] of Object.entries(overrides)) {
        if (existingKey !== key) next[existingKey] = value
    }
    return next
}
