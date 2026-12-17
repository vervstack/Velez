import type {CouchdbInstance} from "@/app/api/velez/couchdb_api.pb"

export const COUCHDB_NAME_PREFIX = "couchdb_"

export function couchdbInstanceNameOf(serviceName: string): string | undefined {
    if (!serviceName.startsWith(COUCHDB_NAME_PREFIX)) return undefined
    return serviceName.slice(COUCHDB_NAME_PREFIX.length) || undefined
}

export function sortCouchdbInstancesByName(instances: CouchdbInstance[]): CouchdbInstance[] {
    return [...instances].sort((a, b) => (a.displayName ?? a.name ?? "").localeCompare(b.displayName ?? b.name ?? ""))
}
