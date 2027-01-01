import {describe, expect, it} from "vitest"

import {buildPreviewRequest, PreviewForm} from "@/dialogs/CreateServiceDialog/processes/buildPreviewRequest.ts"
import {initialRoles, pickRoot, pickService} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"

function newForm(overrides: Partial<PreviewForm> = {}): PreviewForm {
    return {
        containerId: "a",
        environment: "",
        serviceName: " app ",
        pattern: "generic",
        roles: initialRoles("a"),
        ...overrides,
    }
}

describe("buildPreviewRequest", () => {
    it("builds a generic request with a trimmed name and no role ids by default", () => {
        expect(buildPreviewRequest(newForm())).toEqual({
            containerId: "a",
            environment: "",
            serviceName: "app",
            generic: {},
        })
    })

    it("returns nothing while the service name is empty", () => {
        expect(buildPreviewRequest(newForm({serviceName: "  "}))).toBeNull()
    })

    it("builds clickhouse and redis preview requests through registerRequest", () => {
        const ch = buildPreviewRequest(newForm({pattern: "clickhouse", serviceName: " analytics "}))
        expect(ch?.serviceName).toBe("clickhouse_analytics")
        expect(ch?.registerRequest?.clickhouse).toEqual({instanceName: "analytics"})

        const redis = buildPreviewRequest(newForm({pattern: "redis", serviceName: "redis_cache"}))
        expect(redis?.serviceName).toBe("redis_cache")
        expect(redis?.registerRequest?.redis).toEqual({instanceName: "cache"})
        expect(redis).not.toHaveProperty("generic")

        expect(buildPreviewRequest(newForm({pattern: "redis", serviceName: "redis_"}))).toBeNull()
    })

    it("carries the chosen pattern kind", () => {
        expect(buildPreviewRequest(newForm({pattern: "postgres"}))).toHaveProperty("pg", {})
        expect(buildPreviewRequest(newForm({pattern: "registry"}))).toHaveProperty("registry", {})
        expect(buildPreviewRequest(newForm({pattern: "runner"}))).toHaveProperty("runner", {})
    })

    it("sends the service container id and keeps the chosen pattern when another member is the service", () => {
        const req = buildPreviewRequest(newForm({pattern: "postgres", roles: pickService(initialRoles("a"), "b")}))

        expect(req).toMatchObject({containerId: "a", serviceContainerId: "b", pg: {}})
        expect(req).not.toHaveProperty("generic")
        expect(req).not.toHaveProperty("rootContainerId")
    })

    it("sends only the root id when the service follows the switched root", () => {
        const req = buildPreviewRequest(newForm({roles: pickRoot(initialRoles("a"), "b", ["a", "b"])}))

        expect(req).toMatchObject({containerId: "a", rootContainerId: "b", generic: {}})
        expect(req).not.toHaveProperty("serviceContainerId")
    })
})
