import type {LayoutEntry} from "@/pages/services/processes/groupContainers.ts"

export type ComposeFilter = "all" | "compose" | "nocompose"

export function filterByCompose(entries: readonly LayoutEntry[], filter: ComposeFilter): LayoutEntry[] {
    if (filter === "all") return [...entries]
    return entries.filter(function matches(entry) {
        return filter === "compose" ? entry.kind === "compose" : entry.kind !== "compose"
    })
}

export function sortComposeFirst(entries: readonly LayoutEntry[]): LayoutEntry[] {
    const compose: LayoutEntry[] = []
    const rest: LayoutEntry[] = []
    entries.forEach(function split(entry) {
        if (entry.kind === "compose") compose.push(entry)
        else rest.push(entry)
    })
    return [...compose, ...rest]
}
