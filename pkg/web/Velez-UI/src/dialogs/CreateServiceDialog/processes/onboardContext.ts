import type {DockerContainer, RegisterContainerRequest, RegisterContainerRequestRunnerPattern} from "@/app/api/velez"
import type {PreviewBlock} from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.tsx"
import {RunnerProvider} from "@/app/api/velez"
import {
    hasRoleChange,
    initialRoles,
    RegisterRoles,
    serviceIdOf,
} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"
import {
    ADOPTABLE_SCREENS,
    ProductScreen,
    suggestedScreenOf,
} from "@/dialogs/CreateServiceDialog/processes/serviceScreen.ts"

export interface OnboardFormState {
    request: RegisterContainerRequest | null
    isRecreating: boolean
    hasPublishedPorts: boolean
    blockReason?: string
    // GitHub runner credentials pre-flight: credentialsError carries the
    // ValidateRunnerCredentials failure for inline display, credentialsChecked
    // the scope/target/token signature that passed. The wizard may only
    // proceed when the signature in the current form was checked.
    credentialsError?: string
    credentialsChecked?: string
}

export interface OnboardContext {
    container: DockerContainer
    containers: DockerContainer[]
    environment?: string
    roles: RegisterRoles
    serviceNameDraft?: string
    screen?: ProductScreen
    form?: OnboardFormState
    preview?: PreviewBlock[] | null
    previewRequest?: RegisterContainerRequest
    previewToken?: string
    targetYaml?: string
    isPreviewLoading?: boolean
    previewError?: string
}

export function initialOnboardContext(container: DockerContainer, networkMembers: DockerContainer[]): OnboardContext {
    const containerId = container.id ?? ""
    const seen = new Set<string>([containerId])
    const members = networkMembers.filter((member) => {
        const memberId = member.id ?? ""
        if (!memberId || seen.has(memberId)) return false
        seen.add(memberId)
        return true
    })
    const suggested = suggestedScreenOf(container.suggestedPattern)
    const isSuggestedAdoptable = suggested !== undefined && (ADOPTABLE_SCREENS as string[]).includes(suggested)

    return {
        container,
        containers: [container, ...members],
        ...(isSuggestedAdoptable ? {screen: suggested as ProductScreen} : {}),
        roles: initialRoles(containerId),
    }
}

export function nameOfContainer(context: OnboardContext, containerId: string): string {
    return context.containers.find((member) => member.id === containerId)?.name ?? ""
}

export function serviceNameOf(context: OnboardContext): string {
    return context.serviceNameDraft ?? nameOfContainer(context, serviceIdOf(context.roles))
}

export function isRootChanged(context: OnboardContext): boolean {
    return context.roles.rootId !== context.container.id
}

const ROLE_CHANGE_TYPED_SCREENS: ProductScreen[] = ["postgres", "couchdb"]

export function serviceContainerOf(context: OnboardContext): DockerContainer {
    const serviceId = serviceIdOf(context.roles)
    return context.containers.find((member) => member.id === serviceId) ?? context.container
}

export function serviceTypeScreenOf(context: OnboardContext): ProductScreen | undefined {
    const suggested = suggestedScreenOf(serviceContainerOf(context).suggestedPattern)
    if (suggested !== undefined && (ADOPTABLE_SCREENS as string[]).includes(suggested)) {
        return suggested as ProductScreen
    }
    return undefined
}

export function enabledScreensOf(context: OnboardContext): ProductScreen[] {
    const typed = serviceTypeScreenOf(context)
    if (typed === undefined) return ["generic"]
    if (hasRoleChange(context.roles, context.container.id ?? "") && !ROLE_CHANGE_TYPED_SCREENS.includes(typed)) {
        return ["generic"]
    }
    return ["generic", typed]
}

export function selectedScreenOf(context: OnboardContext): ProductScreen | undefined {
    const enabled = enabledScreensOf(context)
    if (context.screen !== undefined && enabled.includes(context.screen)) return context.screen
    const typed = serviceTypeScreenOf(context)
    if (typed !== undefined && enabled.includes(typed)) return typed
    return "generic"
}

export function packCandidateForScreen(
    context: OnboardContext, screen: ProductScreen,
): DockerContainer | undefined {
    if (screen === "generic" || !(ADOPTABLE_SCREENS as string[]).includes(screen)) return undefined
    const serviceId = serviceIdOf(context.roles)
    return context.containers.find((member) =>
        member.id !== serviceId && suggestedScreenOf(member.suggestedPattern) === screen)
}

export function isTypeStepReady(context: OnboardContext): boolean {
    return selectedScreenOf(context) !== undefined
}

// githubRunnerOf returns the runner pattern of a GitHub-runner form request -
// the only kind that needs the ValidateRunnerCredentials pre-flight.
export function githubRunnerOf(form: OnboardFormState): RegisterContainerRequestRunnerPattern | undefined {
    const runner = form.request?.runner

    if (!runner || runner.provider !== RunnerProvider.GITHUB) return undefined

    return runner
}

// runnerCredentialsSignature identifies the scope/target/token triple a
// credentials check was run against; a form is advanceable only when the
// checked signature matches the triple it currently carries.
export function runnerCredentialsSignature(form: OnboardFormState): string {
    const runner = githubRunnerOf(form)
    if (!runner) return ""

    return [runner.scope ?? "", runner.target ?? "", runner.accessToken ?? ""].join("\n")
}

// isReviewReady gates the wizard's review step: a complete request, no
// credentials error, and - for a GitHub runner - a passed credentials check
// for exactly the scope/target/token in the form.
export function isReviewReady(context: OnboardContext): boolean {
    const form = context.form
    if (form?.request == null) return false
    if (form.credentialsError) return false

    const runner = githubRunnerOf(form)
    if (runner && runner.target && runner.accessToken) {
        return form.credentialsChecked === runnerCredentialsSignature(form)
    }

    return true
}

export function networkModeOf(container: DockerContainer, context: OnboardContext): string {
    const ownerId = container.networkOwnerContainerId
    if (ownerId) {
        const ownerName = nameOfContainer(context, ownerId) || context.container.name
        return `container:${ownerName ?? ""}`
    }

    const names = (container.networks ?? []).map((network) => network.networkName).filter(Boolean)
    return names.length > 0 ? names.join(", ") : "default"
}

export function hasOnboardRisks(context: OnboardContext): boolean {
    return (context.preview ?? []).some((block) => block.status === "ONBOARD_PREVIEW_STATUS_UNSUPPORTED")
}

export function isDiffReady(context: OnboardContext): boolean {
    return context.preview != null && !!context.previewToken && context.previewRequest === context.form?.request &&
        !context.isPreviewLoading && !context.previewError
}

export function isDiffBusy(context: OnboardContext): boolean {
    return context.isPreviewLoading ?? false
}
