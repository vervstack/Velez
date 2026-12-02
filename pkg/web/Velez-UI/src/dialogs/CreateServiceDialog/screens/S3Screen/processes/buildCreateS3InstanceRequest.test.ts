import {describe, expect, it} from "vitest"

import {
    buildCreateS3InstanceRequest,
    CreateS3InstanceFormState,
} from "@/dialogs/CreateServiceDialog/screens/S3Screen/processes/buildCreateS3InstanceRequest.ts"

const BASE: CreateS3InstanceFormState = {
    name: "  main  ",
    environment: "",
    box: "small",
    isPortExposed: false,
    port: "",
    region: "",
    isWebUiEnabled: false,
}

describe("buildCreateS3InstanceRequest", () => {
    it("returns null when the name is blank", () => {
        expect(buildCreateS3InstanceRequest({...BASE, name: "   "})).toBeNull()
    })

    it("returns null when the name violates the instance name pattern", () => {
        expect(buildCreateS3InstanceRequest({...BASE, name: "Main Bucket"})).toBeNull()
    })

    it("trims the name, locks replication to 1 and omits the optional fields", () => {
        expect(buildCreateS3InstanceRequest(BASE)).toEqual({
            name: "main",
            environment: undefined,
            box: "small",
            isPortPublished: false,
            exposeToPort: undefined,
            replicationFactor: 1,
            region: undefined,
            enableWebUi: false,
        })
    })

    it.each([
        {isPortExposed: false, port: "65536", expected: undefined},
        {isPortExposed: true, port: "", expected: undefined},
        {isPortExposed: true, port: "  ", expected: undefined},
        {isPortExposed: true, port: "1", expected: 1},
        {isPortExposed: true, port: "65535", expected: 65535},
    ])("maps port $port with exposure $isPortExposed to $expected", ({isPortExposed, port, expected}) => {
        expect(buildCreateS3InstanceRequest({...BASE, isPortExposed, port}))
            .toMatchObject({name: "main", isPortPublished: isPortExposed, exposeToPort: expected})
    })

    it.each(["0", "-1", "1.5", "1e2", "65536"])("rejects invalid exposed port %s", (port) => {
        expect(buildCreateS3InstanceRequest({...BASE, isPortExposed: true, port})).toBeNull()
    })

    it("forwards the region and the web UI flag", () => {
        const req = buildCreateS3InstanceRequest({...BASE, region: " eu ", isWebUiEnabled: true})

        expect(req?.region).toBe("eu")
        expect(req?.enableWebUi).toBe(true)
    })
})
