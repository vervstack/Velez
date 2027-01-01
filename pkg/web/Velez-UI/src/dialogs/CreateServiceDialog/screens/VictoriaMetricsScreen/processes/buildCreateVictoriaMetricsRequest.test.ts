import {describe, expect, it} from "vitest"

import {
    buildCreateVictoriaMetricsRequest,
} from "@/dialogs/CreateServiceDialog/screens/VictoriaMetricsScreen/processes/buildCreateVictoriaMetricsRequest.ts"

describe("buildCreateVictoriaMetricsRequest", () => {
    it("builds clean create payload without environment or empty port", () => {
        const req = buildCreateVictoriaMetricsRequest({name: "metrics", box: "small", exposePort: false, port: ""})
        expect(req).toEqual({name: "metrics", box: "small", isPortPublished: false})
        expect(req && "environment" in req).toBe(false)
        expect(req && "port" in req).toBe(false)
    })

    it("includes parsed port only when published and rejects invalid input", () => {
        expect(buildCreateVictoriaMetricsRequest({name: "metrics", box: "medium", exposePort: true, port: "8428"}))
            .toEqual({name: "metrics", box: "medium", isPortPublished: true, port: 8428})
        expect(
            buildCreateVictoriaMetricsRequest({name: "metrics", box: "small", exposePort: true, port: "abc"}),
        ).toBeNull()
        expect(buildCreateVictoriaMetricsRequest({name: "Bad!", box: "small", exposePort: false, port: ""})).toBeNull()
    })
})
