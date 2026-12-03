import {describe, expect, it} from "vitest"

import {suggestInstanceName} from "@/dialogs/OnboardS3InstanceDialog/processes/suggestInstanceName.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"

describe("suggestInstanceName", () => {
    it.each([
        ["/Garage.Main", "garage-main"],
        ["_A", "a-s3"],
        ["---", "garage"],
        ["x".repeat(34), "x".repeat(32)],
    ])("returns a valid suggestion for %s", (containerName, expected) => {
        const name = suggestInstanceName(containerName)
        expect(name).toBe(expected)
        expect(validateInstanceName(name)).toBeUndefined()
    })
})
