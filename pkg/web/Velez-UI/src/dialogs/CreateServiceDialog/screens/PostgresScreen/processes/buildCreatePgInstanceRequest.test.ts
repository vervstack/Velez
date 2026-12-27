import {describe, expect, it} from "vitest"

import {
    buildCreatePgInstanceRequest,
} from "@/dialogs/CreateServiceDialog/screens/PostgresScreen/processes/buildCreatePgInstanceRequest.ts"

describe("buildCreatePgInstanceRequest", () => {
    it("returns null when the name is blank", () => {
        const req = buildCreatePgInstanceRequest({
            name: "  ",
            environment: "",
            box: "small",
            exposePort: false,
            port: "",
            ownerService: "",
        })

        expect(req).toBeNull()
    })

    it("returns null when the name violates the instance name pattern", () => {
        const req = buildCreatePgInstanceRequest({
            name: "My DB",
            environment: "",
            box: "small",
            exposePort: false,
            port: "",
            ownerService: "",
        })

        expect(req).toBeNull()
    })

    it("omits optional fields when they are not set", () => {
        const req = buildCreatePgInstanceRequest({
            name: "my-db",
            environment: "",
            box: "small",
            exposePort: false,
            port: "",
            ownerService: "",
        })

        expect(req).toEqual({
            name: "my-db",
            environment: undefined,
            box: "small",
            isPortPublished: false,
            exposeToPort: undefined,
            ownerService: undefined,
        })
    })

    it("includes exposeToPort only when exposePort is checked and a port is set", () => {
        const req = buildCreatePgInstanceRequest({
            name: "my-db",
            environment: "prod",
            box: "large",
            exposePort: true,
            port: "5432",
            ownerService: "my-service",
        })

        expect(req).toEqual({
            name: "my-db",
            environment: undefined,
            box: "large",
            isPortPublished: true,
            exposeToPort: 5432,
            ownerService: "my-service",
        })
    })

    it("uses the default box when the form supplies an unknown value", () => {
        const req = buildCreatePgInstanceRequest({
            name: "my-db",
            environment: "",
            box: "unknown",
            exposePort: false,
            port: "",
            ownerService: "",
        })

        expect(req?.box).toBe("small")
    })

    it.each([
        {exposePort: false, port: "65536", expected: undefined},
        {exposePort: true, port: "", expected: undefined},
        {exposePort: true, port: "  ", expected: undefined},
        {exposePort: true, port: "1", expected: 1},
        {exposePort: true, port: "65535", expected: 65535},
    ])("maps port $port with exposure $exposePort to $expected", ({exposePort, port, expected}) => {
        const req = buildCreatePgInstanceRequest({
            name: "my-db",
            environment: "",
            box: "small",
            exposePort,
            port,
            ownerService: "",
        })

        expect(req).toMatchObject({name: "my-db", isPortPublished: exposePort, exposeToPort: expected})
    })

    it.each(["0", "-1", "1.5", "1e2", "65536"])("rejects invalid exposed port %s", (port) => {
        const req = buildCreatePgInstanceRequest({
            name: "my-db",
            environment: "",
            box: "small",
            exposePort: true,
            port,
            ownerService: "",
        })

        expect(req).toBeNull()
    })
})
