import type {CreateCouchdbDatabaseRequest} from "@/app/api/velez/couchdb_api.pb"

export function buildCreateCouchdbDatabaseRequest(instanceName: string, databaseName: string): CreateCouchdbDatabaseRequest | null {
    const name = databaseName.trim()
    return name ? {instanceName, name} : null
}
