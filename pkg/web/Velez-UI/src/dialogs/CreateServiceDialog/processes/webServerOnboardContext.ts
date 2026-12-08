import type {
    GetOnboardPreviewRequest,
    OnboardWebServerRequest,
} from "@/app/api/velez/webserver_api.pb"
import {
    defaultProbe,
    isProbeValid,
    toProbe,
    type ProbeForm,
} from "@/dialogs/CreateServiceDialog/components/ProbeFields/ProbeFields.tsx"
import type {PreviewBlock} from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.tsx"
import {validateWebServerName} from "@/processes/mappings/instanceName.ts"

export interface WebServerOnboardSelection {
    containerName: string
    environment: string
}

export interface WebServerOnboardContext {
    selection?: WebServerOnboardSelection
    containerNameDraft: string
    nameDraft: string
    environmentDraft: string
    liveness: ProbeForm
    readiness: ProbeForm
    restartNow: boolean
    preview: PreviewBlock[] | null
    targetYaml: string
    isPreviewLoading: boolean
    previewError: string
}

export function initialWebServerOnboardContext(selection?: WebServerOnboardSelection): WebServerOnboardContext {
    return {
        selection,
        containerNameDraft: "",
        nameDraft: selection?.containerName ?? "",
        environmentDraft: selection?.environment ?? "",
        liveness: defaultProbe,
        readiness: defaultProbe,
        restartNow: false,
        preview: null,
        targetYaml: "",
        isPreviewLoading: false,
        previewError: "",
    }
}

export function containerNameOf(context: WebServerOnboardContext): string {
    return context.selection?.containerName ?? context.containerNameDraft.trim()
}

export function environmentOf(context: WebServerOnboardContext): string | undefined {
    return (context.selection?.environment ?? context.environmentDraft) || undefined
}

export function serviceNameOf(context: WebServerOnboardContext): string {
    return context.nameDraft.trim() || containerNameOf(context)
}

export function nameErrorOf(context: WebServerOnboardContext): string | undefined {
    return validateWebServerName(serviceNameOf(context))
}

export function isDetailsReady(context: WebServerOnboardContext): boolean {
    return Boolean(containerNameOf(context)) && !nameErrorOf(context)
}

export function areProbesReady(context: WebServerOnboardContext): boolean {
    return isProbeValid(context.liveness) && isProbeValid(context.readiness)
}

export function isReviewReady(context: WebServerOnboardContext): boolean {
    return context.preview != null && !context.isPreviewLoading
}

export function isReviewBusy(context: WebServerOnboardContext): boolean {
    return context.isPreviewLoading
}

export function hasUnsupportedPreviewBlocks(context: WebServerOnboardContext): boolean {
    return (context.preview ?? []).some((block) => block.status === "ONBOARD_PREVIEW_STATUS_UNSUPPORTED")
}

export function previewRequestOf(context: WebServerOnboardContext): GetOnboardPreviewRequest {
    return {
        containerName: containerNameOf(context),
        environment: environmentOf(context),
        livenessProbe: toProbe(context.liveness),
        readinessProbe: toProbe(context.readiness),
    }
}

export function onboardRequestOf(context: WebServerOnboardContext): OnboardWebServerRequest {
    return {
        containerName: containerNameOf(context),
        name: context.nameDraft.trim() || undefined,
        environment: environmentOf(context),
        restartNow: context.restartNow,
        livenessProbe: toProbe(context.liveness),
        readinessProbe: toProbe(context.readiness),
    }
}
