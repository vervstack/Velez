import {describe, expect, it} from "vitest"

import {buildCreateCouchdbRequest} from "./buildCreateCouchdbRequest.ts"

const form = {name: "notes", environment: "", box: "small", exposePort: false, port: "", ownerService: "", adminUsername: "admin"}

describe("buildCreateCouchdbRequest", () => {
    it("builds a request with an owner binding and published port", () => {
        expect(buildCreateCouchdbRequest({...form, exposePort: true, port: "5984", ownerService: "app"})).toMatchObject({
            name: "notes", adminUsername: "admin", isPortPublished: true, port: 5984, ownerService: "app",
        })
    })

    it("rejects missing credentials and invalid names or ports", () => {
        expect(buildCreateCouchdbRequest({...form, adminUsername: " "})).toBeNull()
        expect(buildCreateCouchdbRequest({...form, name: ""})).toBeNull()
        expect(buildCreateCouchdbRequest({...form, exposePort: true, port: "99999"})).toBeNull()
    })
})
