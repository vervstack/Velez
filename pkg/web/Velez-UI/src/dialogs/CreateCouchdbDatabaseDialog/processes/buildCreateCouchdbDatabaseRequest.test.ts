import {expect, it} from "vitest"
import {buildCreateCouchdbDatabaseRequest} from "./buildCreateCouchdbDatabaseRequest.ts"

it("validates and trims the database name", () => {
    expect(buildCreateCouchdbDatabaseRequest("couchdb_app", " ")).toBeNull()
    expect(buildCreateCouchdbDatabaseRequest("couchdb_app", " data ")).toEqual({
        instanceName: "couchdb_app", name: "data",
    })
})
