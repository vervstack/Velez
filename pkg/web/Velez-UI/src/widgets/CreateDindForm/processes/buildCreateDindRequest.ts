import type {CreateDindRequest} from "@/app/api/velez/dind_api.pb"
import {validateDnsInstanceName} from "@/processes/mappings/instanceName.ts"

interface CreateDindFormState {
    name: string
    environment: string
    isSysboxEnabled: boolean
    exposeSocket?: boolean
    socketHostPort?: string
    portRanges?: {fromPort: number; toPort: number}[]
}

export function buildCreateDindRequest(form: CreateDindFormState): CreateDindRequest | null {
    const trimmedName = form.name.trim()
    if (!trimmedName || validateDnsInstanceName(trimmedName)) return null

    return {
        name: trimmedName,
        environment: undefined,
        isSysboxEnabled: form.isSysboxEnabled,
        ...(form.exposeSocket ? {
            exposeSocket: true,
            ...(form.socketHostPort?.trim() ? {socketHostPort: Number(form.socketHostPort)} : {}),
        } : {}),
        ...(form.portRanges?.length ? {portRanges: form.portRanges} : {}),
    }
}
