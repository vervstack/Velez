import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import OnboardConfirm from "@/dialogs/CreateServiceDialog/components/OnboardConfirm/OnboardConfirm.tsx"
import {initialOnboardContext, type OnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"

vi.mock("@vervstack/chures", () => ({
    ConfirmDialog: ({onConfirm, onClose}: {onConfirm(): void, onClose(): void}) => (
        <><button onClick={onConfirm}>Accept risks and onboard</button><button onClick={onClose}>Cancel risks</button></>
    ),
}))
vi.mock("@/dialogs/CreateServiceDialog/components/RestartConfirm/RestartConfirm.tsx", () => ({
    default: ({onConfirm, onCancel}: {onConfirm(): void, onCancel(): void}) => (
        <><button onClick={onConfirm}>Confirm restart</button><button onClick={onCancel}>Cancel restart</button></>
    ),
}))
vi.mock("@/dialogs/CreateServiceDialog/components/RootSwitchConfirm/RootSwitchConfirm.tsx", () => ({
    default: ({onConfirm}: {onConfirm(): void}) => <button onClick={onConfirm}>Confirm root switch</button>,
}))

function context(isRecreating: boolean): OnboardContext {
    return {
        ...initialOnboardContext({id: "c1", name: "app"}, []),
        form: {request: {generic: {}}, isRecreating, hasPublishedPorts: false},
        preview: [{status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}],
    }
}

describe("OnboardConfirm", () => {
    it("asks for risks before restart and proceeds only after both confirmations", () => {
        const onConfirm = vi.fn()
        render(<OnboardConfirm context={context(true)} onConfirm={onConfirm} onCancel={vi.fn()}/>)
        fireEvent.click(screen.getByText("Accept risks and onboard"))
        expect(onConfirm).not.toHaveBeenCalled()
        fireEvent.click(screen.getByText("Confirm restart"))
        expect(onConfirm).toHaveBeenCalledOnce()
    })

    it("accepts risks without another prompt when no recreation is required", () => {
        const onConfirm = vi.fn()
        render(<OnboardConfirm context={context(false)} onConfirm={onConfirm} onCancel={vi.fn()}/>)
        fireEvent.click(screen.getByText("Accept risks and onboard"))
        expect(onConfirm).toHaveBeenCalledOnce()
    })

    it("asks for risks before confirming a root switch", () => {
        const onConfirm = vi.fn()
        const state = context(true)
        state.roles.rootId = "other"
        render(<OnboardConfirm context={state} onConfirm={onConfirm} onCancel={vi.fn()}/>)
        fireEvent.click(screen.getByText("Accept risks and onboard"))
        expect(onConfirm).not.toHaveBeenCalled()
        fireEvent.click(screen.getByText("Confirm root switch"))
        expect(onConfirm).toHaveBeenCalledOnce()
    })

    it("cancels without onboarding", () => {
        const onConfirm = vi.fn()
        const onCancel = vi.fn()
        render(<OnboardConfirm context={context(true)} onConfirm={onConfirm} onCancel={onCancel}/>)
        fireEvent.click(screen.getByText("Cancel risks"))
        expect(onConfirm).not.toHaveBeenCalled()
        expect(onCancel).toHaveBeenCalledOnce()
    })
})
