import {AuthRpcKind} from "@/processes/api/auth.ts"
import type {AuthRpcGroup} from "@/processes/api/auth.ts"

export type RpcFilter = "all" | "readonly" | "read-write" | "delete"

export const FILTER_KIND_MAP: Record<Exclude<RpcFilter, "all">, AuthRpcKind> = {
    readonly: AuthRpcKind.AUTH_RPC_KIND_READ_ONLY,
    "read-write": AuthRpcKind.AUTH_RPC_KIND_READ_WRITE,
    delete: AuthRpcKind.AUTH_RPC_KIND_DELETE,
}

export function matchesFilter(kind: AuthRpcKind | undefined, filter: RpcFilter): boolean {
    if (filter === "all") return true
    return kind === FILTER_KIND_MAP[filter]
}

export function filterGroups(groups: AuthRpcGroup[], filter: RpcFilter, search = ""): AuthRpcGroup[] {
    const query = search.trim().toLowerCase()
    const result: AuthRpcGroup[] = []

    for (const group of groups) {
        const groupMatches = (group.name || "").toLowerCase().includes(query)
        const methods = (group.methods || []).filter(method => {
            const matchesQuery = !query || groupMatches || (method.name || "").toLowerCase().includes(query)
            return matchesFilter(method.kind, filter) && matchesQuery
        })
        if (methods.length > 0) {
            result.push({...group, methods})
        }
    }

    return result
}

export function setMethodsSelected(current: string[], targets: string[], selected: boolean): string[] {
    const next = new Set(current)
    for (const target of targets) {
        if (selected) next.add(target)
        else next.delete(target)
    }
    return Array.from(next)
}

export function selectedInList(methods: string[], selected: Set<string>): number {
    let count = 0
    for (const method of methods) {
        if (selected.has(method)) count++
    }
    return count
}

export function kindShortLabel(kind: AuthRpcKind | undefined): string {
    switch (kind) {
        case AuthRpcKind.AUTH_RPC_KIND_READ_ONLY:
            return "RO"
        case AuthRpcKind.AUTH_RPC_KIND_DELETE:
            return "DEL"
        case AuthRpcKind.AUTH_RPC_KIND_READ_WRITE:
        default:
            return "RW"
    }
}
