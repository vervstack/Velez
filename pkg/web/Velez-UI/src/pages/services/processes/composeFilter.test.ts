import {describe, expect, it} from "vitest"

import {filterByCompose, sortComposeFirst} from "@/pages/services/processes/composeFilter.ts"
import type {LayoutEntry} from "@/pages/services/processes/groupContainers.ts"

const singleA: LayoutEntry = {kind: "single", container: {id: "a", name: "a"}}
const singleB: LayoutEntry = {kind: "single", container: {id: "b", name: "b"}}
const compose: LayoutEntry = {
    kind: "compose",
    project: "shop",
    items: [
        {kind: "single", container: {id: "c1"}},
        {kind: "single", container: {id: "c2"}},
    ],
}

describe("composeFilter", () => {
    it("filters entries by compose kind", () => {
        const entries = [singleA, compose, singleB]
        expect(filterByCompose(entries, "all")).toEqual(entries)
        expect(filterByCompose(entries, "compose")).toEqual([compose])
        expect(filterByCompose(entries, "nocompose")).toEqual([singleA, singleB])
    })

    it("puts compose entries first while keeping relative order of the rest", () => {
        expect(sortComposeFirst([singleA, compose, singleB])).toEqual([compose, singleA, singleB])
    })
})
