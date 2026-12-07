import {describe, expect, it} from "vitest"

import {RunnerProvider, RunnerScope, ServicePattern} from "@/app/api/velez"
import {
    initialRunnerForm,
    parseRunnerProvider,
    parseRunnerScope,
} from "@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts"

describe("runnerDefaults", () => {
    it("parses provider and scope enum names and rejects anything else", () => {
        expect(parseRunnerProvider("GITHUB")).toBe(RunnerProvider.GITHUB)
        expect(parseRunnerProvider("GITLAB")).toBe(RunnerProvider.GITLAB)
        expect(parseRunnerProvider("RUNNER_PROVIDER_UNSPECIFIED")).toBeUndefined()
        expect(parseRunnerProvider("bitbucket")).toBeUndefined()
        expect(parseRunnerProvider(undefined)).toBeUndefined()

        expect(parseRunnerScope("REPO")).toBe(RunnerScope.REPO)
        expect(parseRunnerScope("ORG")).toBe(RunnerScope.ORG)
        expect(parseRunnerScope("RUNNER_SCOPE_UNSPECIFIED")).toBeUndefined()
        expect(parseRunnerScope("")).toBeUndefined()
    })

    it("prefills the form from the suggested defaults", () => {
        const form = initialRunnerForm({
            suggestedRunnerDefaults: {
                provider: "GITLAB",
                scope: "ORG",
                target: "acme",
                baseUrl: "https://gitlab.example",
                labels: ["a", "b"],
            },
        })

        expect(form).toMatchObject({
            provider: RunnerProvider.GITLAB,
            scope: RunnerScope.ORG,
            target: "acme",
            baseUrl: "https://gitlab.example",
            labels: "a, b",
            accessToken: "",
            registrationToken: "",
        })
    })

    it("falls back to the suggested pattern, then the image, for the provider", () => {
        const byPattern = initialRunnerForm({suggestedPattern: ServicePattern.SERVICE_PATTERN_GITLAB_RUNNER})
        const byImage = initialRunnerForm({imageName: "myoung34/github-runner:latest"})

        expect(byPattern.provider).toBe(RunnerProvider.GITLAB)
        expect(byImage.provider).toBe(RunnerProvider.GITHUB)
    })

    it("leaves the provider unset and the scope on repo when nothing is known", () => {
        const form = initialRunnerForm({imageName: "alpine"})

        expect(form.provider).toBeUndefined()
        expect(form.scope).toBe(RunnerScope.REPO)
        expect(form.target).toBe("")
    })
})

describe("isGithubRegistrationToken", () => {
    it("recognizes every PAT shape as not-a-registration-token", async () => {
        const {isGithubRegistrationToken} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        for (const token of ["ghp_abcdefghijklmnop", "github_pat_11ABCDEFG0abcdEFG", "gho_abcdefghijklmnop",
            "ghu_abcdefghijklmnop", "ghs_abcdefghijklmnop", "ghr_abcdefghijklmnop"]) {
            expect(isGithubRegistrationToken(token), token).toBe(false)
        }
    })

    it("treats the ephemeral add-runner token as a registration token", async () => {
        const {isGithubRegistrationToken} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        expect(isGithubRegistrationToken("AAD2M2R7abcdefghijklmnopqrstuvw")).toBe(true)
    })

    it("treats empty and blank as neither", async () => {
        const {isGithubRegistrationToken} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        expect(isGithubRegistrationToken("")).toBe(false)
        expect(isGithubRegistrationToken("   ")).toBe(false)
    })
})

describe("runner settings deep links", () => {
    it("builds the repo runner settings link once a target is filled", async () => {
        const {githubRunnerSettingsLink} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        expect(githubRunnerSettingsLink(RunnerScope.REPO, "acme/app"))
            .toBe("https://github.com/acme/app/settings/actions/runners/new")
    })

    it("builds the org runner settings link for org scope", async () => {
        const {githubRunnerSettingsLink} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        expect(githubRunnerSettingsLink(RunnerScope.ORG, "acme"))
            .toBe("https://github.com/organizations/acme/settings/actions/runners/new")
    })

    it("stays empty without a target", async () => {
        const {githubRunnerSettingsLink} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        expect(githubRunnerSettingsLink(RunnerScope.REPO, "  ")).toBe("")
    })

    it("builds the gitlab project access tokens link from base url and target", async () => {
        const {gitlabProjectAccessTokensLink} = await import("@/dialogs/CreateServiceDialog/processes/runnerDefaults.ts")

        expect(gitlabProjectAccessTokensLink("https://gitlab.example.com/", "group/project"))
            .toBe("https://gitlab.example.com/group/project/-/settings/access_tokens")
        expect(gitlabProjectAccessTokensLink("", "group/project")).toBe("")
        expect(gitlabProjectAccessTokensLink("https://gitlab.example.com", "")).toBe("")
    })
})
