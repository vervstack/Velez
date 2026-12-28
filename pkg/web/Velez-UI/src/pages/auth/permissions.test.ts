import {describe, expect, it} from "vitest"

import {AuthRpcKind} from "@/processes/api/auth.ts"
import type {AuthRpcGroup} from "@/processes/api/auth.ts"
import {filterGroups, setMethodsSelected} from "@/pages/auth/permissions"

const groups: AuthRpcGroup[] = [{
    name: "VelezAPI",
    fullName: "velez_api.VelezAPI",
    methods: [
        {name: "ListSmerds", fullMethod: "/velez_api.VelezAPI/ListSmerds", kind: AuthRpcKind.AUTH_RPC_KIND_READ_ONLY},
        {name: "CreateSmerd", fullMethod: "/velez_api.VelezAPI/CreateSmerd", kind: AuthRpcKind.AUTH_RPC_KIND_READ_WRITE},
        {name: "DropSmerd", fullMethod: "/velez_api.VelezAPI/DropSmerd", kind: AuthRpcKind.AUTH_RPC_KIND_DELETE},
    ],
}]

describe("auth permission filters", () => {
    it("filters by readonly and delete classes and by search", () => {
        const ro = filterGroups(groups, "readonly")
        expect(ro[0].methods?.map(m => m.name)).toEqual(["ListSmerds"])

        const del = filterGroups(groups, "delete")
        expect(del[0].methods?.map(m => m.name)).toEqual(["DropSmerd"])

        const searched = filterGroups(groups, "all", "create")
        expect(searched[0].methods?.map(m => m.name)).toEqual(["CreateSmerd"])
        expect(filterGroups(groups, "readonly", "drop")).toHaveLength(0)
    })

    it("toggles target sets without duplicates", () => {
        const next = setMethodsSelected(["a"], ["a", "b"], true)
        expect(next).toEqual(["a", "b"])
        expect(setMethodsSelected(next, ["a"], false)).toEqual(["b"])
    })
})
