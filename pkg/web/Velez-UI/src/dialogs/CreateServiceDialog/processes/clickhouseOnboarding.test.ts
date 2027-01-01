import {describe, expect, it} from "vitest"

import {ServicePattern} from "@/app/api/velez"
import type {DockerContainer} from "@/app/api/velez"
import {buildRegisterContainerRequest, type RegisterContainerForm} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import {buildPreviewRequest} from "@/dialogs/CreateServiceDialog/processes/buildPreviewRequest.ts"
import {
    ADOPTABLE_SCREENS, PRODUCT_CARDS, registerPatternOf, suggestedScreenOf,
} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"
import {enabledScreensOf, initialOnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"

function baseForm(): RegisterContainerForm {
    return {
        containerId: "cid1",
        environment: "",
        serviceName: "metrics_ch",
        pattern: "clickhouse",
        clickhouseLogin: {username: "admin_ch", password: "ch-pass-123"},
        links: [],
        isClusterMode: false,
        isKeepingPorts: true,
        ports: [],
    }
}

describe("ClickHouse typed onboarding", () => {
    it("builds clickhouse oneof payload with clickhouse_ serviceName and bare instanceName", () => {
        const req = buildRegisterContainerRequest(baseForm())
        expect(req).not.toBeNull()
        expect(req?.serviceName).toBe("clickhouse_metrics_ch")
        expect(req?.clickhouse).toEqual({
            instanceName: "metrics_ch", adminUsername: "admin_ch", adminPassword: "ch-pass-123",
        })
        expect(req?.generic).toBeUndefined()
    })

    it("does not double-prefix an already prefixed serviceName and omits blank credentials", () => {
        const form = {...baseForm(), serviceName: "clickhouse_metrics_ch", clickhouseLogin: {username: "", password: ""}}
        const req = buildRegisterContainerRequest(form)
        expect(req?.serviceName).toBe("clickhouse_metrics_ch")
        expect(req?.clickhouse).toEqual({instanceName: "metrics_ch"})
    })

    it("rejects invalid instance names and never populates role-change overrides by default", () => {
        const bad = {...baseForm(), serviceName: "Bad Name"}
        expect(buildRegisterContainerRequest(bad)).toBeNull()

        const req = buildRegisterContainerRequest(baseForm())
        expect(req?.rootContainerId).toBeUndefined()
        expect(req?.serviceContainerId).toBeUndefined()
    })

    it("registers ClickHouse as adoptable screen, suggested pattern and register pattern", () => {
        expect(ADOPTABLE_SCREENS).toContain("clickhouse")
        expect(PRODUCT_CARDS.some((card) => card.screen === "clickhouse")).toBe(true)
        expect(registerPatternOf("clickhouse")).toBe("clickhouse")
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_CLICKHOUSE)).toBe("clickhouse")
    })

    it("keeps ClickHouse out of role-change typed screens", () => {
        const container: DockerContainer = {
            id: "cid1", name: "ch-app", suggestedPattern: ServicePattern.SERVICE_PATTERN_CLICKHOUSE,
        }
        const base = initialOnboardContext(container, [])
        const context = {
            ...base,
            roles: {rootId: "other-id"},
        }
        expect(enabledScreensOf(context)).toEqual(["generic"])
    })

    it("builds preview request carrying registerRequest.clickhouse for preview labels", () => {
        const preview = buildPreviewRequest({
            containerId: "cid1", environment: "", serviceName: "metrics_ch", pattern: "clickhouse",
            roles: {rootId: "cid1"},
        })
        expect(preview?.serviceName).toBe("clickhouse_metrics_ch")
        expect(preview?.registerRequest?.clickhouse).toEqual({instanceName: "metrics_ch"})
        expect(preview?.registerRequest?.serviceName).toBe("clickhouse_metrics_ch")
    })
})
