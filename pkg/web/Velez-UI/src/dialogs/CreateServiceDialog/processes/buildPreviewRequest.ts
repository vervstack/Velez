import type {PreviewRegisterContainerRequest} from "@/app/api/velez"
import {RegisterPattern} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import {
    RegisterRoles,
    roleIdsOf,
} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"

export interface PreviewForm {
    containerId: string
    environment: string
    serviceName: string
    pattern: RegisterPattern
    roles: RegisterRoles
}

type PatternFields = Pick<PreviewRegisterContainerRequest, "generic" | "pg" | "registry" | "runner">

function patternOf(pattern: RegisterPattern): PatternFields {
    if (pattern === "postgres") return {pg: {}}
    if (pattern === "registry") return {registry: {}}
    if (pattern === "runner") return {runner: {}}
    return {generic: {}}
}

export function buildPreviewRequest(form: PreviewForm): PreviewRegisterContainerRequest | null {
    const serviceName = form.serviceName.trim()
    if (!form.containerId || !serviceName) return null

    return {
        containerId: form.containerId,
        environment: form.environment || undefined,
        serviceName,
        ...roleIdsOf(form.roles, form.containerId),
        ...patternOf(form.pattern),
    } as PreviewRegisterContainerRequest
}
