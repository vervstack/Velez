import {describe, expect, it} from "vitest"

import {
    validateCronName, validateDnsInstanceName, validateDockerName, validateInstanceName,
    validateServiceName, validateWebServerName,
} from "@/processes/mappings/instanceName.ts"

const MESSAGE =
    "Instance name must be 2-32 characters: lowercase letters, digits, - and _, starting with a letter or digit"

describe("validateInstanceName", () => {
    it.each(["ft", "a1", "my-db_1", "a".repeat(32), "", "  ft  "])("accepts %j", (name) => {
        expect(validateInstanceName(name)).toBeUndefined()
    })

    it.each(["a".repeat(33), "a", "Foo", "-x", "_x", "x y", "x.y"])("rejects %j with the message", (name) => {
        expect(validateInstanceName(name)).toBe(MESSAGE)
    })
})


describe("name rules", () => {
    it.each(["ab", "a-b", "a".repeat(32)])("accepts DNS instance name %s", (name) => {
        expect(validateDnsInstanceName(name)).toBeUndefined()
    })
    it.each(["a", "a-", "a_b", "a".repeat(33)])("rejects DNS instance name %s", (name) => {
        expect(validateDnsInstanceName(name)).toBeDefined()
    })
    it("matches the service and webserver rules", () => {
        expect(validateServiceName("AB_1")).toBeUndefined()
        expect(validateServiceName("ab-")).toBeDefined()
        expect(validateServiceName("abcd\n")).toBeDefined()
        expect(validateWebServerName("Foo-1")).toBeUndefined()
        expect(validateWebServerName("x")).toBeDefined()
    })
    it("matches Docker and cron name rules", () => {
        expect(validateDockerName("a")).toBeDefined()
        expect(validateDockerName("A.b-2")).toBeUndefined()
        expect(validateCronName("a")).toBeUndefined()
        expect(validateCronName("a b")).toBeDefined()
        expect(validateCronName("abcd\n")).toBeDefined()
        expect(validateDockerName("abcd\n")).toBeDefined()
    })
})
