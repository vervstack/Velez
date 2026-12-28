import {describe, expect, it} from "vitest"

import {buildCreateDindRequest} from "@/widgets/CreateDindForm/processes/buildCreateDindRequest.ts"

describe("buildCreateDindRequest", () => {
    it("returns null when the name is blank", () => {
        expect(buildCreateDindRequest({name: "  ", environment: "", isSysboxEnabled: true})).toBeNull()
    })

    it("returns null when the name is not a valid instance name", () => {
        expect(buildCreateDindRequest({name: "Bad Name", environment: "", isSysboxEnabled: true})).toBeNull()
    })

    it("trims the name and omits an empty environment", () => {
        expect(buildCreateDindRequest({name: " ci ", environment: " ", isSysboxEnabled: true})).toEqual({
            name: "ci",
            environment: undefined,
            isSysboxEnabled: true,
        })
    })

    it("includes exposure settings when provided", () => {
        expect(buildCreateDindRequest({
            name: "ci", environment: "", isSysboxEnabled: true, exposeSocket: true, socketHostPort: "2376",
            portRanges: [{fromPort: 80, toPort: 80}],
        })).toEqual({
            name: "ci", environment: undefined, isSysboxEnabled: true, exposeSocket: true, socketHostPort: 2376,
            portRanges: [{fromPort: 80, toPort: 80}],
        })
    })

    it("omits the environment and passes the sysbox flag through", () => {
        expect(buildCreateDindRequest({name: "ci", environment: "PROD", isSysboxEnabled: false})).toEqual({
            name: "ci",
            environment: undefined,
            isSysboxEnabled: false,
        })
    })
})

describe("auto socket port", () => {
    it("omits socketHostPort when blank and socketPortError allows empty", async () => {
        const {socketPortError} = await import("@/widgets/DindPortRangesEditor/processes/portRanges.ts")
        expect(socketPortError("", [])).toBe("")
        expect(buildCreateDindRequest({
            name: "ci", environment: "", isSysboxEnabled: false, exposeSocket: true, socketHostPort: "  ",
        })).toEqual({name: "ci", environment: undefined, isSysboxEnabled: false, exposeSocket: true})
    })
})
