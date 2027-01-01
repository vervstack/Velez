import {describe, expect, it} from "vitest"

import {buildCreateRedisRequest} from "@/dialogs/CreateServiceDialog/screens/RedisScreen/processes/buildCreateRedisRequest.ts"

describe("buildCreateRedisRequest", () => {
    it("builds one standalone create request with optional environment and port exposure", () => {
        const req = buildCreateRedisRequest({
            name: " cache ",
            environment: "default",
            box: "small",
            exposePort: true,
            port: "16379",
            ownerService: "app",
        })

        expect(req).toEqual({
            name: "cache",
            environment: undefined,
            box: "small",
            isPortPublished: true,
            port: 16379,
            ownerService: "app",
        })
    })

    it("rejects invalid names and invalid explicit ports", () => {
        expect(buildCreateRedisRequest({
            name: "Bad Name", environment: "", box: "small", exposePort: false, port: "", ownerService: "",
        })).toBeNull()
        expect(buildCreateRedisRequest({
            name: "cache", environment: "", box: "small", exposePort: true, port: "99999", ownerService: "",
        })).toBeNull()
    })
})
