import {describe, expect, it} from "vitest"

import {RunnerProvider, ServicePattern} from "@/app/api/velez"
import {
    PRODUCT_CARDS,
    registerPatternOf,
    serviceTypeLabel,
    runnerProviderOf,
    screenTitle,
    suggestedScreenOf,
} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"

describe("serviceScreen", () => {
    it("maps runner screens to their provider and every other screen to none", () => {
        expect(runnerProviderOf("githubRunner")).toBe(RunnerProvider.GITHUB)
        expect(runnerProviderOf("gitlabRunner")).toBe(RunnerProvider.GITLAB)
        expect(runnerProviderOf("postgres")).toBeUndefined()
        expect(runnerProviderOf("picker")).toBeUndefined()
    })

    it("titles the picker and every product screen", () => {
        expect(screenTitle("picker")).toBe("Create service")
        PRODUCT_CARDS.forEach((card) => expect(screenTitle(card.screen)).not.toBe(""))
    })

    it("maps a container's suggested pattern to the matching screen", () => {
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_POSTGRES)).toBe("postgres")
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_REDIS)).toBe("redis")
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_CLICKHOUSE)).toBe("clickhouse")
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_GITHUB_RUNNER)).toBe("githubRunner")
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_GITLAB_RUNNER)).toBe("gitlabRunner")
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_REGISTRY)).toBe("registry")
    })

    it("suggests nothing for an unspecified or missing pattern", () => {
        expect(suggestedScreenOf(ServicePattern.SERVICE_PATTERN_UNSPECIFIED)).toBeUndefined()
        expect(suggestedScreenOf(undefined)).toBeUndefined()
    })

    it("maps every screen to the register pattern it submits", () => {
        expect(registerPatternOf("postgres")).toBe("postgres")
        expect(registerPatternOf("redis")).toBe("redis")
        expect(registerPatternOf("clickhouse")).toBe("clickhouse")
        expect(registerPatternOf("registry")).toBe("registry")
        expect(registerPatternOf("githubRunner")).toBe("runner")
        expect(registerPatternOf("gitlabRunner")).toBe("runner")
        expect(registerPatternOf("generic")).toBe("generic")
        expect(registerPatternOf("picker")).toBe("generic")
    })

    it("labels the service type and falls back to a generic container", () => {
        expect(serviceTypeLabel("postgres")).toBe("PostgreSQL")
        expect(serviceTypeLabel("picker")).toBe("Generic container")
        expect(serviceTypeLabel(undefined)).toBe("Generic container")
    })
})
