import {describe, expect, it} from "vitest"

import {
    buildCreateTempoRequest,
} from "@/dialogs/CreateServiceDialog/screens/TempoScreen/processes/buildCreateTempoRequest.ts"

describe("buildCreateTempoRequest", () => {
    it("builds clean create payload without environment or empty port", () => {
        const req = buildCreateTempoRequest({name: "traces", box: "small", exposePort: false, port: ""})
        expect(req).toEqual({name: "traces", box: "small", isPortPublished: false})
        expect(req && "environment" in req).toBe(false)
        expect(req && "port" in req).toBe(false)
    })

    it("includes parsed port only when published and rejects invalid input", () => {
        const published = buildCreateTempoRequest({name: "traces", box: "small", exposePort: true, port: "3200"})
        expect(published).toEqual({name: "traces", box: "small", isPortPublished: true, port: 3200})
        expect(buildCreateTempoRequest({name: "traces", box: "small", exposePort: true, port: "-1"})).toBeNull()
        expect(buildCreateTempoRequest({name: "a b", box: "small", exposePort: false, port: ""})).toBeNull()
    })
})
