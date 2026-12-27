import {describe, expect, it} from "vitest"

import {
    initialPortRows, makeRange, rowsToRanges, socketPortError,
} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"

describe("port ranges", () => {
    it("converts empty and single rows", () => {
        expect(initialPortRows()).toEqual([])
        expect(rowsToRanges([])).toEqual({ranges: [], error: ""})
        expect(rowsToRanges([{kind: "single", port: "80"}]).ranges).toEqual([{fromPort: 80, toPort: 80}])
        expect(makeRange({kind: "single", port: " 80 "})).toEqual({kind: "range", from: "80", to: "80"})
    })

    it("rejects invalid and reversed ports", () => {
        for (const port of ["0", "65536", "1.5", " 10", "-1", "abc"]) {
            expect(rowsToRanges([{kind: "single", port}]).error).toBeTruthy()
        }
        expect(rowsToRanges([{kind: "range", from: "20", to: "10"}]).error).toBeTruthy()
    })

    it("rejects overlaps and more than 500 ports", () => {
        const first = {kind: "range" as const, from: "10", to: "20"}
        expect(rowsToRanges([first, {kind: "range", from: "20", to: "30"}]).error).toBeTruthy()
        expect(rowsToRanges([first, {kind: "single", port: "15"}]).error).toBeTruthy()
        expect(rowsToRanges([{kind: "range", from: "1", to: "501"}]).error).toBeTruthy()
        expect(socketPortError("15", [{fromPort: 10, toPort: 20}])).toBeTruthy()
    })
})
