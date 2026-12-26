import {CouchdbAPI} from "@/app/api/velez/couchdb_api.pb"
import type {
    CreateCouchdbInstanceRequest,
    CreateCouchdbDatabaseRequest,
    DeleteCouchdbDatabaseRequest,
    SetupCouchdbReplicationRequest,
} from "@/app/api/velez/couchdb_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class CouchdbService extends ApiService {
    listInstances() {
        return this.execute((init) => CouchdbAPI.ListCouchdbInstances({}, init))
    }

    createInstance(req: CreateCouchdbInstanceRequest) {
        return this.mutate((init) => CouchdbAPI.CreateCouchdbInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => CouchdbAPI.DropCouchdbInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => CouchdbAPI.GetCouchdbInstanceCredentials({name}, init))
    }

    listDatabases(instanceName: string) {
        return this.execute((init) => CouchdbAPI.ListCouchdbDatabases({instanceName}, init))
    }

    createDatabase(req: CreateCouchdbDatabaseRequest) {
        return this.mutate((init) => CouchdbAPI.CreateCouchdbDatabase(req, init))
    }

    deleteDatabase(req: DeleteCouchdbDatabaseRequest) {
        return this.mutate((init) => CouchdbAPI.DeleteCouchdbDatabase(req, init))
    }

    setupReplication(req: SetupCouchdbReplicationRequest) {
        return this.mutate((init) => CouchdbAPI.SetupCouchdbReplication(req, init))
    }

    replicationStatus(targetInstance: string) {
        return this.execute((init) => CouchdbAPI.GetCouchdbReplicationStatus({targetInstance}, init))
    }

    deleteReplication(targetInstance: string) {
        return this.mutate((init) => CouchdbAPI.DeleteCouchdbReplication({targetInstance}, init))
    }
}

export const couchdbService = new CouchdbService()
