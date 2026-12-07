import {afterEach, describe, expect, it, vi} from "vitest"

import {OpenWizardDialog} from "@/dialogs/StepsDialog/openWizardDialog.tsx"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import {initialWebServerOnboardContext} from "@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts"

vi.mock("@/dialogs/StepsDialog/openWizardDialog.tsx", () => ({OpenWizardDialog: vi.fn()}))

function openedProps() {
    return vi.mocked(OpenWizardDialog).mock.calls[0][0]
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("openWebServerOnboardDialog", () => {
    it("lists the details, probes and review steps with an Onboard action", () => {
        openWebServerOnboardDialog()

        expect(openedProps().steps.map((step) => step.label)).toEqual(["Details", "Health probes", "Review"])
        expect(openedProps().steps[2].nextLabel).toBe("Onboard")
    })

    it("names the container in the header when preselected", () => {
        openWebServerOnboardDialog({containerName: "nginx-1", environment: "prod"})

        expect(openedProps().header).toEqual({icon: "⇪", eyebrow: "Onboard WebServer", eyebrowDetail: "nginx-1"})
    })

    it("keeps the selected container and environment in the wizard context", () => {
        openWebServerOnboardDialog({containerName: "nginx-1", environment: "prod"})

        expect(openedProps().initialContext).toEqual(initialWebServerOnboardContext({containerName: "nginx-1", environment: "prod"}))
        expect(initialWebServerOnboardContext({containerName: "nginx-1", environment: "prod"}).nameDraft).toBe("nginx-1")
    })

    it("lets the details step proceed only with a container and a valid name", async () => {
        openWebServerOnboardDialog()
        const {isDetailsReady} = await import("@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts")
        const context = initialWebServerOnboardContext()

        expect(isDetailsReady(context)).toBe(false)
        expect(isDetailsReady({...context, containerNameDraft: "nginx-1"})).toBe(true)
        expect(isDetailsReady({...context, containerNameDraft: "nginx-1", nameDraft: "BAD NAME!"})).toBe(false)
    })

    it("lets the review step proceed only once the preview loaded", async () => {
        openWebServerOnboardDialog()
        const {isReviewReady} = await import("@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts")
        const context = initialWebServerOnboardContext()

        expect(isReviewReady(context)).toBe(false)
        expect(isReviewReady({...context, preview: []})).toBe(true)
    })

    it("confirms the finish only when the preview has unsupported blocks", async () => {
        openWebServerOnboardDialog()
        const {hasUnsupportedPreviewBlocks} = await import("@/dialogs/CreateServiceDialog/processes/webServerOnboardContext.ts")
        const context = initialWebServerOnboardContext()

        expect(hasUnsupportedPreviewBlocks(context)).toBe(false)
        expect(hasUnsupportedPreviewBlocks({
            ...context,
            preview: [{kind: "lifecycle", title: "Compose", status: "ONBOARD_PREVIEW_STATUS_UNSUPPORTED"}],
        })).toBe(true)
    })
})
