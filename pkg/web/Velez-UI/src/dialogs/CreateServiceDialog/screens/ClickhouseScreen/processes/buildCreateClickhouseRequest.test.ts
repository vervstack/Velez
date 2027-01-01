import {describe, expect, it} from "vitest"

import {buildCreateClickhouseRequest} from "@/dialogs/CreateServiceDialog/screens/ClickhouseScreen/processes/buildCreateClickhouseRequest.ts"
import {buildAddClickhouseNodeRequest} from "@/dialogs/AddClickhouseNodeDialog/processes/buildAddClickhouseNodeRequest.ts"

describe("ClickHouse request builders", () => {
    it("builds single-node create request with default admin user and unpublished http port", () => {
        const req = buildCreateClickhouseRequest({
            name: "analytics", environment: "", box: "small", adminUsername: "", exposePort: false, port: "9999", ownerService: "",
        })
        expect(req).toEqual({name: "analytics", adminUsername: "default", isPortPublished: false, box: "small"})
    })

    it("includes host port only when exposure enabled and rejects invalid ports", () => {
        const exposed = buildCreateClickhouseRequest({
            name: "analytics", environment: "", box: "medium", adminUsername: "chadmin", exposePort: true, port: "18123", ownerService: "web",
        })
        expect(exposed?.port).toBe(18123)
        expect(exposed?.isPortPublished).toBe(true)
        expect(exposed?.ownerService).toBe("web")

        const invalid = buildCreateClickhouseRequest({
            name: "analytics", environment: "", box: "small", adminUsername: "default", exposePort: true, port: "70000", ownerService: "",
        })
        expect(invalid).toBeNull()

        expect(buildCreateClickhouseRequest({
            name: "BAD", environment: "", box: "small", adminUsername: "default", exposePort: false, port: "", ownerService: "",
        })).toBeNull()
    })

    it("builds AddNode replica default and shard cross-machine ports cleanly", () => {
        const replica = buildAddClickhouseNodeRequest("clickhouse_root", {
            name: "replica2", role: "", box: "small", exposePort: false, port: "",
            reachableHost: "", raftReachableHost: "", nativePort: "", interserverPort: "", raftPort: "",
        })
        expect(replica).toEqual({
            targetName: "clickhouse_root", name: "replica2", role: "replica", box: "small", isPortPublished: false,
        })

        const shard = buildAddClickhouseNodeRequest("root", {
            name: "shard2", role: "shard", box: "medium", exposePort: true, port: "18124",
            reachableHost: "10.0.0.5", raftReachableHost: "10.0.0.6", nativePort: "19000", interserverPort: "19009", raftPort: "19234",
        })
        expect(shard?.role).toBe("shard")
        expect(shard?.reachableHost).toBe("10.0.0.5")
        expect(shard?.raftReachableHost).toBe("10.0.0.6")
        expect(shard?.nativePort).toBe(19000)
        expect(shard?.interserverPort).toBe(19009)
        expect(shard?.raftPort).toBe(19234)
        expect(shard?.port).toBe(18124)
    })
})
