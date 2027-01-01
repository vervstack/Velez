import {describe, expect, it} from "vitest"

import {
    buildCreateGrafanaRequest,
} from "@/dialogs/CreateServiceDialog/screens/GrafanaScreen/processes/buildCreateGrafanaRequest.ts"

describe("buildCreateGrafanaRequest", () => {
    const base = {
        name: "main",
        box: "small",
        exposePort: true,
        port: "",
        includeLoki: true,
        includeVictoriaMetrics: true,
        includeTempo: true,
        includeAlloy: true,
    }

    it("defaults all stack options to true and omits port when host port is empty", () => {
        const req = buildCreateGrafanaRequest(base)
        expect(req).toEqual({
            name: "main",
            box: "small",
            isPortPublished: true,
            includeLoki: true,
            includeVictoriaMetrics: true,
            includeTempo: true,
            includeAlloy: true,
        })
        expect(req && "port" in req).toBe(false)
        expect(req && "environment" in req).toBe(false)
    })

    it("passes explicit unchecked stack flags and numeric port", () => {
        const req = buildCreateGrafanaRequest({
            ...base,
            box: "medium",
            port: "13000",
            includeLoki: false,
            includeTempo: false,
        })
        expect(req).toEqual({
            name: "main",
            box: "medium",
            isPortPublished: true,
            port: 13000,
            includeLoki: false,
            includeVictoriaMetrics: true,
            includeTempo: false,
            includeAlloy: true,
        })
    })

    it("omits port when exposure is off and rejects invalid names or ports", () => {
        expect(buildCreateGrafanaRequest({...base, exposePort: false, port: "3000"})).not.toHaveProperty("port")
        expect(buildCreateGrafanaRequest({...base, name: "Bad Name!"})).toBeNull()
        expect(buildCreateGrafanaRequest({...base, name: "  "})).toBeNull()
        expect(buildCreateGrafanaRequest({...base, port: "99999"})).toBeNull()
    })
})
