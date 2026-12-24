import {describe, expect, it} from "vitest"

import {sidecarNamesForContainer} from "@/processes/onboarding/useOnboardingNetworkLookup.ts"

describe("sidecarNamesForContainer", () => {
    it("returns sorted nonempty names belonging to the requested root", () => {
        const containers = [
            {name: "zebra", networkOwnerContainerId: "root"},
            {name: "alpha", networkOwnerContainerId: "root"},
            {networkOwnerContainerId: "root"},
            {name: "other", networkOwnerContainerId: "other"},
        ]
        expect(sidecarNamesForContainer(containers, "root")).toEqual(["alpha", "zebra"])
        expect(sidecarNamesForContainer(containers)).toEqual([])
    })
})
