import type {NavId} from "@/widgets/sidebar/Sidebar.tsx"

const LABEL_TO_NAV_ID: Record<string, NavId> = {
    "service-pgaas": "postgres",
    "service-s3": "s3",
    "service-couchdb": "couchdb",
    "service-clickhouse": "clickhouse",
    "service-redis": "redis",
    "service-registry": "registries",
    "resource-registry": "registries",
    "service-dind": "dinds",
    "resource-dind": "dinds",
    "service-haproxy": "haproxy",
    "service-webserver": "webservers",
    "service-runner-gitlab": "runners",
    "service-runner-github": "runners",
    "service-dms": "dms",
    "service-grafana": "grafana",
    "service-loki": "loki",
    "service-victoriametrics": "victoriametrics",
    "service-tempo": "tempo",
}

const PREFIX_TO_NAV_ID: [string, NavId][] = [
    ["pgaas_", "postgres"],
    ["s3_", "s3"],
    ["couchdb_", "couchdb"],
    ["clickhouse_", "clickhouse"],
    ["redis_", "redis"],
    ["cr_", "registries"],
    ["haproxy_", "haproxy"],
    ["gitlab_runner_", "runners"],
    ["github_runner_", "runners"],
    ["grafana_", "grafana"],
    ["loki_", "loki"],
    ["victoriametrics_", "victoriametrics"],
    ["tempo_", "tempo"],
]

interface ServiceNavIdInput {
    labels?: string[]
    serviceName: string
    isDind?: boolean
    isVcn?: boolean
}

export function serviceTypeToNavId(
    {labels = [], serviceName, isDind = false, isVcn = false}: ServiceNavIdInput,
): NavId {
    for (const label of labels) {
        const navId = LABEL_TO_NAV_ID[label]
        if (navId) return navId
    }

    if (isDind) return "dinds"
    if (isVcn) return "vcn"

    const prefixMatch = PREFIX_TO_NAV_ID.find(([prefix]) => serviceName.startsWith(prefix))
    return prefixMatch?.[1] ?? "services"
}
