import {describe, expect, it} from "vitest"

import {
    buildCreateLokiRequest,
} from "@/dialogs/CreateServiceDialog/screens/LokiScreen/processes/buildCreateLokiRequest.ts"

describe("buildCreateLokiRequest", () => {
    it("builds clean create payload without environment or empty port", () => {
        const req = buildCreateLokiRequest({name: " logs ", box: "small", exposePort: false, port: ""})
        expect(req).toEqual({name: "logs", box: "small", isPortPublished: false})
        expect(req && "environment" in req).toBe(false)
        expect(req && "port" in req).toBe(false)
    })

    it("includes parsed port only when published and rejects invalid input", () => {
        const published = buildCreateLokiRequest({name: "logs", box: "large", exposePort: true, port: "13100"})
        expect(published).toEqual({name: "logs", box: "large", isPortPublished: true, port: 13100})
        expect(buildCreateLokiRequest({name: "logs", box: "large", exposePort: true, port: "0"})).toBeNull()
        expect(buildCreateLokiRequest({name: "X", box: "small", exposePort: false, port: ""})).toBeNull()
    })
})
