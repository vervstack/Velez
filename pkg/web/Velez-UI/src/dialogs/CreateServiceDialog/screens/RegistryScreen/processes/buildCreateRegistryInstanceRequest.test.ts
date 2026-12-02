import {describe, expect, it} from "vitest"

import {
    buildCreateRegistryInstanceRequest,
} from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/processes/buildCreateRegistryInstanceRequest.ts"
import {
    DEFAULT_REGISTRY_STORAGE,
} from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/processes/registryStorage.ts"

const BASE = {
    name: "my-registry",
    environment: "",
    box: "small",
    exposePort: true,
    port: "",
    ownerService: "",
    enableUi: false,
    storage: DEFAULT_REGISTRY_STORAGE,
}

describe("buildCreateRegistryInstanceRequest", () => {
    it.each([
        {exposePort: false, port: "65536", expected: undefined},
        {exposePort: true, port: "", expected: undefined},
        {exposePort: true, port: "  ", expected: undefined},
        {exposePort: true, port: "1", expected: 1},
        {exposePort: true, port: "65535", expected: 65535},
    ])("maps port $port with exposure $exposePort to $expected", ({exposePort, port, expected}) => {
        expect(buildCreateRegistryInstanceRequest({...BASE, exposePort, port}))
            .toMatchObject({name: "my-registry", isPortPublished: exposePort, exposeToPort: expected})
    })

    it.each(["0", "-1", "1.5", "1e2", "65536"])("rejects invalid exposed port %s", (port) => {
        expect(buildCreateRegistryInstanceRequest({...BASE, port})).toBeNull()
    })
})
