import {describe, expect, it} from "vitest"

import {CouchdbBackendRole, HaproxyEngine} from "@/processes/api/haproxy.ts"
import {
    canProceedFromBackends,
    canProceedFromInstance,
    createRequest,
    type HaproxyWizardContext,
    initialContext,
} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"

function context(patch: Partial<HaproxyWizardContext> = {}): HaproxyWizardContext {
    return {...initialContext, name: "proxy", ...patch}
}

describe("HAProxy wizard requests", () => {
    it("uses the selected built-in box and disables publication", () => {
        expect(createRequest(context({box: "large", isPortExposed: false, port: "15432"}))).toMatchObject({
            name: "proxy",
            box: "large",
            publishPort: false,
        })
        expect(createRequest(context()).port).toBeUndefined()
    })

    it("omits the port for automatic publication", () => {
        const request = createRequest(context({isPortExposed: true, port: ""}))

        expect(request.box).toBe("small")
        expect(request.publishPort).toBe(true)
        expect(request.port).toBeUndefined()
    })

    it("sends an explicit publication port", () => {
        expect(createRequest(context({isPortExposed: true, port: "15432"}))).toMatchObject({
            publishPort: true,
            port: 15432,
        })
    })

    it("blocks the step while availability is invalid", () => {
        expect(canProceedFromInstance(context({isPortExposed: true, port: "5432", isPortValid: false}))).toBe(false)
    })

    it("accepts blank automatic ports and rejects invalid explicit ports", () => {
        expect(canProceedFromInstance(context({isPortExposed: true, port: ""}))).toBe(true)
        expect(canProceedFromInstance(context({isPortExposed: true, port: "5432"}))).toBe(true)

        for (const port of ["0", "-1", "1.5", "65536"]) {
            expect(canProceedFromInstance(context({isPortExposed: true, port}))).toBe(false)
        }
    })

    it("builds a CouchDB request with CouchDB backends and gates on non-empty backends", () => {
        const couchdbBackends = [{name: "sc", endpoint: {host: "10.0.0.1", port: 5984}, role: CouchdbBackendRole.PRIMARY}]
        const ctx = context({engine: HaproxyEngine.HAPROXY_ENGINE_COUCHDB, couchdbBackends})

        expect(canProceedFromBackends(context({engine: HaproxyEngine.HAPROXY_ENGINE_COUCHDB}))).toBe(false)
        expect(canProceedFromBackends(ctx)).toBe(true)
        expect(canProceedFromBackends(context())).toBe(true)

        const req = createRequest(ctx)
        expect(req.engine).toBe(HaproxyEngine.HAPROXY_ENGINE_COUCHDB)
        expect(req.couchdbBackends).toEqual(couchdbBackends)
        expect(req.backends).toBeUndefined()
        expect(req.masterPgInstance).toBeUndefined()
    })
})
