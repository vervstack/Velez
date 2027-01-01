import {describe, expect, it} from "vitest"

import {ServicePattern} from "@/app/api/velez"
import type {DockerContainer} from "@/app/api/velez"
import {enabledScreensOf, initialOnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"

function container(id: string): DockerContainer {
    return {
        id,
        name: `cache-${id}`,
        imageName: "redis:7.4",
        suggestedPattern: ServicePattern.SERVICE_PATTERN_REDIS,
    }
}

describe("Redis typed onboarding context", () => {
    it("autoselects redis on Type when pattern is SERVICE_PATTERN_REDIS", () => {
        const ctx = initialOnboardContext(container("a"), [])
        expect(ctx.screen).toBe("redis")
        expect(enabledScreensOf(ctx)).toEqual(["generic", "redis"])
    })

    it("keeps role changes generic-only for Redis", () => {
        const ctx = initialOnboardContext(container("a"), [container("b")])
        const changed = {
            ...ctx,
            roles: {...ctx.roles, rootId: "b"},
        }
        expect(enabledScreensOf(changed)).toEqual(["generic"])
    })
})
