import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import OnboardConfirm from "@/dialogs/CreateServiceDialog/components/OnboardConfirm/OnboardConfirm.tsx"
import {initialOnboardContext, type OnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"

vi.mock("@/processes/queries/control_plane.ts", () => ({IsStatefullModeEnabled: () => false}))

function context(roles: {rootId: string}, risks = false): OnboardContext {
    return {
        ...initialOnboardContext({id: "c1", name: "app"}, [{id: "c2", name: "vpn"}]),
        roles,
        form: {request: {generic: {}}, isRecreating: true, hasPublishedPorts: true},
        preview: risks ? [{status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}] : [],
    }
}

describe("OnboardConfirm", () => {
    it("confirms onboarding directly in one click without closing", () => {
        const onConfirm = vi.fn()
        const onCancel = vi.fn()
        render(<OnboardConfirm context={context({rootId: "c1"})} onConfirm={onConfirm} onCancel={onCancel}/>)

        fireEvent.click(screen.getByRole("button", {name: "Onboard"}))

        expect(onConfirm).toHaveBeenCalledOnce()
        expect(onCancel).not.toHaveBeenCalled()
    })

    it("shows risk and root-switch notes in one card and confirms once", () => {
        const onConfirm = vi.fn()
        render(<OnboardConfirm context={context({rootId: "c2"}, true)} onConfirm={onConfirm} onCancel={vi.fn()}/>)

        expect(screen.getByText(/not supported and have no vervonomicon equivalent/)).toBeInTheDocument()
        expect(screen.getByText(/vpn becomes the network root/)).toBeInTheDocument()

        fireEvent.click(screen.getByRole("button", {name: "Accept risks and onboard"}))
        expect(onConfirm).toHaveBeenCalledOnce()
    })

    it("does not treat non-red statuses as risks and cancels via onCancel", () => {
        const onConfirm = vi.fn()
        const onCancel = vi.fn()
        const ctx = context({rootId: "c1"})
        ctx.preview = [{status: "ONBOARD_PREVIEW_STATUS_NOT_EXPORTED"}]
        render(<OnboardConfirm context={ctx} onConfirm={onConfirm} onCancel={onCancel}/>)

        fireEvent.click(screen.getByRole("button", {name: "Cancel"}))
        expect(onCancel).toHaveBeenCalledOnce()
        expect(onConfirm).not.toHaveBeenCalled()
    })
})
