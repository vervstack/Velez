import {describe, expect, it} from "vitest"

import {buildAddRedisNodeRequest, type AddRedisFormState} from "@/dialogs/AddRedisDialog/processes/buildAddRedisNodeRequest.ts"

function form(overrides: Partial<AddRedisFormState> = {}): AddRedisFormState {
    return {
        name: "replica1",
        box: "small",
        exposePort: false,
        port: "",
        sourceEndpoint: "",
        sourcePassword: "",
        replicaAnnounceHost: "",
        replicaAnnouncePort: "",
        ...overrides,
    }
}

describe("buildAddRedisNodeRequest", () => {
    it("builds a replica request attached to target with optional cross-machine source password", () => {
        const minimal = buildAddRedisNodeRequest(form(), "redis_master")
        expect(minimal?.name).toBe("replica1")
        expect(minimal?.targetName).toBe("redis_master")
        expect(minimal?.sourcePassword).toBeUndefined()

        const cross = buildAddRedisNodeRequest(form({
            sourceEndpoint: "10.0.0.8:6379",
            sourcePassword: "pw",
            replicaAnnounceHost: "10.0.0.9",
            replicaAnnouncePort: "16379",
        }), "redis_master")
        expect(cross?.sourceMasterEndpoint).toBe("10.0.0.8:6379")
        expect(cross?.sourcePassword).toBe("pw")
        expect(cross?.replicaAnnounceHost).toBe("10.0.0.9")
        expect(cross?.replicaAnnouncePort).toBe(16379)
    })

    it("rejects invalid node names, endpoints and announce ports", () => {
        expect(buildAddRedisNodeRequest(form({name: "!" }), "redis_master")).toBeNull()
        expect(buildAddRedisNodeRequest(form({sourceEndpoint: "no-port"}), "redis_master")).toBeNull()
        expect(buildAddRedisNodeRequest(form({replicaAnnouncePort: "0"}), "redis_master")).toBeNull()
    })
})
