import type {PreviewRegisterContainerRequest} from "@/app/api/velez"
import {RegisterPattern} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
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
    const rawName = form.serviceName.trim()
    if (!form.containerId || !rawName) return null

    if (form.pattern === "clickhouse") {
        const bareName = rawName.replace(/^clickhouse_/i, "")
        if (!bareName || validateInstanceNameForPreview(bareName)) return null
        const prefixed = `clickhouse_${bareName}`
        return {
            containerId: form.containerId,
            environment: "",
            serviceName: prefixed,
            ...roleIdsOf(form.roles, form.containerId),
            registerRequest: {
                containerId: form.containerId,
                environment: "",
                serviceName: prefixed,
                clickhouse: {instanceName: bareName},
            },
        }
    }

    if (form.pattern === "redis") {
        const bareName = rawName.replace(/^redis_/i, "")
        if (!bareName || validateInstanceNameForPreview(bareName)) return null
        const prefixed = `redis_${bareName}`
        return {
            containerId: form.containerId,
            environment: "",
            serviceName: prefixed,
            ...roleIdsOf(form.roles, form.containerId),
            registerRequest: {
                containerId: form.containerId,
                environment: "",
                serviceName: prefixed,
                redis: {instanceName: bareName},
            },
        }
    }

    const serviceName = rawName
    return {
        containerId: form.containerId,
        environment: "",
        serviceName,
        ...roleIdsOf(form.roles, form.containerId),
        ...patternOf(form.pattern),
    } as PreviewRegisterContainerRequest
}

function validateInstanceNameForPreview(name: string): boolean {
    return Boolean(validateInstanceName(name))
}
