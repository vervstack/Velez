import {RunnerProvider, RunnerScope, type DockerContainer, type ServicePattern} from "@/app/api/velez"
import type {RunnerForm} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import {runnerProviderOf, suggestedScreenOf} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"

export function parseRunnerProvider(value?: string): RunnerProvider | undefined {
    if (value === RunnerProvider.GITHUB) return RunnerProvider.GITHUB
    if (value === RunnerProvider.GITLAB) return RunnerProvider.GITLAB
    return undefined
}

export function parseRunnerScope(value?: string): RunnerScope | undefined {
    if (value === RunnerScope.REPO) return RunnerScope.REPO
    if (value === RunnerScope.ORG) return RunnerScope.ORG
    return undefined
}

function providerOfImage(imageName?: string): RunnerProvider | undefined {
    if (!imageName) return undefined
    if (/gitlab/i.test(imageName)) return RunnerProvider.GITLAB
    if (/github/i.test(imageName)) return RunnerProvider.GITHUB
    return undefined
}

function providerOfPattern(pattern?: ServicePattern): RunnerProvider | undefined {
    const screen = suggestedScreenOf(pattern)
    return screen ? runnerProviderOf(screen) : undefined
}

export function initialRunnerForm(container: DockerContainer): RunnerForm {
    const defaults = container.suggestedRunnerDefaults
    const provider = parseRunnerProvider(defaults?.provider) ??
        providerOfPattern(container.suggestedPattern) ??
        providerOfImage(container.imageName)

    return {
        provider,
        scope: parseRunnerScope(defaults?.scope) ?? RunnerScope.REPO,
        target: defaults?.target ?? "",
        baseUrl: defaults?.baseUrl ?? "",
        labels: (defaults?.labels ?? []).join(", "),
        dockerImage: "",
        concurrent: "",
        accessToken: "",
        registrationToken: "",
    }
}

// githubPatPrefixes mirror the Go side (runneraas.validate): token shapes
// GitHub issues for personal access (ghp_, github_pat_) and OAuth apps
// (gho_/ghu_/ghs_/ghr_). Anything else - practically always the 29-char
// uppercase ephemeral registration token from the "Add self-hosted runner"
// page - is treated as a registration token and adopted as-is, never minted.
const githubPatPrefixes = ["ghp_", "github_pat_", "gho_", "ghu_", "ghs_", "ghr_"]

export function isGithubRegistrationToken(token: string): boolean {
    const trimmed = token.trim()
    if (!trimmed) return false

    return !githubPatPrefixes.some((prefix) => trimmed.startsWith(prefix))
}

// githubRunnerSettingsLink builds the "Add self-hosted runner" settings deep
// link for the filled-in target; empty when there is no target yet.
export function githubRunnerSettingsLink(scope: RunnerScope, target: string): string {
    const trimmed = target.trim()
    if (!trimmed) return ""
    if (scope === RunnerScope.ORG) {
        return `https://github.com/organizations/${trimmed}/settings/actions/runners/new`
    }

    return `https://github.com/${trimmed}/settings/actions/runners/new`
}

// gitlabProjectAccessTokensLink builds the project access tokens settings
// deep link from the instance base URL and the project path; empty while
// either is missing.
export function gitlabProjectAccessTokensLink(baseUrl: string, target: string): string {
    const trimmedBase = baseUrl.trim().replace(/\/+$/, "")
    const trimmedTarget = target.trim()
    if (!trimmedBase || !trimmedTarget) return ""

    return `${trimmedBase}/${trimmedTarget}/-/settings/access_tokens`
}
