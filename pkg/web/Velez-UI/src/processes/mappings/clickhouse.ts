import type {ClickhouseInstance} from "@/app/api/velez/clickhouse_api.pb"

export const CLICKHOUSE_NAME_PREFIX = "clickhouse_"
export const CLICKHOUSE_SERVICE_LABEL = "service-clickhouse"

export function clickhouseInstanceNameOf(serviceName: string): string | undefined {
    if (!serviceName.startsWith(CLICKHOUSE_NAME_PREFIX)) return undefined
    return serviceName.slice(CLICKHOUSE_NAME_PREFIX.length) || undefined
}

export function clickhouseBareName(name: string): string {
    return name.startsWith(CLICKHOUSE_NAME_PREFIX) ? name.slice(CLICKHOUSE_NAME_PREFIX.length) : name
}

export function sortClickhouseInstancesByName(instances: ClickhouseInstance[]): ClickhouseInstance[] {
    return [...instances].sort((a, b) => {
        const left = a.displayName || clickhouseBareName(a.name ?? "")
        const right = b.displayName || clickhouseBareName(b.name ?? "")
        return left.localeCompare(right)
    })
}

export function validateClickhouseDatabaseName(name: string): string | undefined {
    if (!name.trim()) return undefined
    if (!/^[a-zA-Z0-9_]+$/.test(name.trim())) return "Only letters, digits and underscores are allowed"
    return undefined
}

export function clickhouseShardSummary(item: ClickhouseInstance): string {
    return `Shard ${item.shard ?? 1} · ${item.replica || item.name || "—"}`
}
