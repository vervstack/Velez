import {describe, expect, it} from "vitest"

import {serviceTypeToNavId} from "@/app/router/serviceNavId.ts"

describe("serviceTypeToNavId", () => {
    it.each([
        [["service-pgaas"], "postgres"],
        [["service-s3"], "s3"],
        [["service-couchdb"], "couchdb"],
        [["service-clickhouse"], "clickhouse"],
        [["service-redis"], "redis"],
        [["service-registry"], "registries"],
        [["service-dind"], "dinds"],
        [["service-haproxy"], "haproxy"],
        [["service-webserver"], "webservers"],
        [["service-runner-gitlab"], "runners"],
        [["service-runner-github"], "runners"],
        [["service-dms"], "dms"],
    ] as const)("maps label %s to its own sidebar item", (labels, expected) => {
        expect(serviceTypeToNavId({labels: [...labels], serviceName: "custom-name"})).toBe(expected)
    })

    it("maps redis_ prefixed service names to the Redis item", () => {
        expect(serviceTypeToNavId({labels: [], serviceName: "redis_cache"})).toBe("redis")
    })

    it("maps clickhouse_ prefixed service names to the ClickHouse item", () => {
        expect(serviceTypeToNavId({labels: [], serviceName: "clickhouse_main"})).toBe("clickhouse")
    })

    it("uses DinD and VCN membership when labels are generic", () => {
        expect(serviceTypeToNavId({labels: ["service-app"], serviceName: "builder", isDind: true})).toBe("dinds")
        expect(serviceTypeToNavId({labels: ["service-app"], serviceName: "tailnet", isVcn: true})).toBe("vcn")
    })

    it("keeps generic services on the Services item", () => {
        expect(serviceTypeToNavId({labels: ["service-app"], serviceName: "my-app"})).toBe("services")
    })
})
