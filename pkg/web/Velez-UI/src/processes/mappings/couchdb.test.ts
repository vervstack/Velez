import {describe, expect, it} from "vitest"

import {couchdbInstanceNameOf, sortCouchdbInstancesByName} from "./couchdb.ts"

describe("couchdb instance names", () => {
    it("extracts only nonempty CouchDB service names", () => {
        expect(couchdbInstanceNameOf("couchdb_example")).toBe("example")
        expect(couchdbInstanceNameOf("couchdb_")).toBeUndefined()
        expect(couchdbInstanceNameOf("other_example")).toBeUndefined()
    })

    it("sorts by display name without mutating the input", () => {
        const instances = [{name: "couchdb_z", displayName: "z"}, {name: "couchdb_a", displayName: "a"}]
        expect(sortCouchdbInstancesByName(instances).map((instance) => instance.displayName)).toEqual(["a", "z"])
        expect(instances[0].displayName).toBe("z")
    })
})
