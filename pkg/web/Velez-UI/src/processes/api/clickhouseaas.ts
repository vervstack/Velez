import {ClickhouseAPI} from "@/app/api/velez/clickhouse_api.pb"
import type {
    AddClickhouseNodeRequest,
    CreateClickhouseDatabaseRequest,
    CreateClickhouseInstanceRequest,
    DeleteClickhouseDatabaseRequest,
} from "@/app/api/velez/clickhouse_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

const DATABASE_OP_TIMEOUT_MS = 60000

class ClickhouseService extends ApiService {
    listInstances() {
        return this.execute((init) => ClickhouseAPI.ListClickhouseInstances({}, init))
    }

    createInstance(req: CreateClickhouseInstanceRequest) {
        return this.mutate((init) => ClickhouseAPI.CreateClickhouseInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => ClickhouseAPI.DropClickhouseInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => ClickhouseAPI.GetClickhouseInstanceCredentials({name}, init))
    }

    addNode(req: AddClickhouseNodeRequest) {
        return this.mutate((init) => ClickhouseAPI.AddClickhouseNode(req, init))
    }

    topology(name: string) {
        return this.execute((init) => ClickhouseAPI.GetClickhouseTopology({name}, init))
    }

    listDatabases(instanceName: string) {
        return this.execute((init) => ClickhouseAPI.ListClickhouseDatabases({instanceName}, init))
    }

    createDatabase(req: CreateClickhouseDatabaseRequest) {
        return this.mutate((init) => ClickhouseAPI.CreateClickhouseDatabase(req, init), DATABASE_OP_TIMEOUT_MS)
    }

    deleteDatabase(req: DeleteClickhouseDatabaseRequest) {
        return this.mutate((init) => ClickhouseAPI.DeleteClickhouseDatabase(req, init), DATABASE_OP_TIMEOUT_MS)
    }
}

export const clickhouseService = new ClickhouseService()
