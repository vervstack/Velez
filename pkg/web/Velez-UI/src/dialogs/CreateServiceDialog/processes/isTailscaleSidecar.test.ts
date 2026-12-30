import {describe, expect, it} from "vitest"

import {isTailscaleSidecar} from "@/dialogs/CreateServiceDialog/processes/isTailscaleSidecar.ts"

describe("isTailscaleSidecar", () => {
    it("recognizes a Tailscale container sharing a network namespace", () => {
        expect(isTailscaleSidecar({imageName: "Tailscale/tailscale", networkOwnerContainerId: "owner"})).toBe(true)
    })

    it("excludes network roots and other sidecars", () => {
        expect(isTailscaleSidecar({imageName: "tailscale/tailscale"})).toBe(false)
        expect(isTailscaleSidecar({imageName: "postgres", networkOwnerContainerId: "owner"})).toBe(false)
    })
})
