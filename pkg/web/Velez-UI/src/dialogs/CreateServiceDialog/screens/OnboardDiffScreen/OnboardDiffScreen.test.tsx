import {useCallback, useState} from "react"
import {render, screen, waitFor} from "@testing-library/react"
import {afterEach, describe, expect, it, vi} from "vitest"

import {initialOnboardContext, isDiffReady, type OnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import OnboardDiffScreen from "@/dialogs/CreateServiceDialog/screens/OnboardDiffScreen/OnboardDiffScreen.tsx"
import {velezService} from "@/processes/api/velez.ts"

vi.mock("@/processes/api/velez.ts", () => ({velezService: {previewRegisterContainer: vi.fn()}}))
vi.mock("@/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.tsx", () => ({
    default: ({targetYaml}: {targetYaml: string}) => <div>{targetYaml}</div>,
}))

const request = {containerId: "c1", serviceName: "app", generic: {}, ports: [{servicePortNumber: 80, exposedTo: 8080}]}

function TestWizard() {
    const [context, setContext] = useState<OnboardContext>({
        ...initialOnboardContext({id: "c1"}, []),
        form: {request, isRecreating: true, hasPublishedPorts: true},
    })

    const updateContext = useCallback(function updateContext(patch: Partial<OnboardContext>) {
        setContext((previous) => ({...previous, ...patch}))
    }, [])

    return <><OnboardDiffScreen {...context} updateContext={updateContext}/><span>{isDiffReady(context) ? "ready" : "waiting"}</span></>
}

afterEach(() => vi.clearAllMocks())

describe("OnboardDiffScreen", () => {
    it("blocks onboarding when the server does not provide a descriptor", async () => {
        vi.mocked(velezService.previewRegisterContainer).mockResolvedValue({containers: []})
        render(<TestWizard/>)

        await waitFor(() => expect(screen.getByText("The onboarding preview is unavailable.")).toBeInTheDocument())
        expect(screen.getByText("waiting")).toBeInTheDocument()
    })

    it("previews the complete request and enables continuation when it arrives", async () => {
        vi.mocked(velezService.previewRegisterContainer).mockResolvedValue({targetYaml: "app: example", blocks: [], previewToken: "token"})
        render(<TestWizard/>)

        await waitFor(() => expect(screen.getByText("ready")).toBeInTheDocument())
        expect(screen.getByText("app: example")).toBeInTheDocument()
        expect(velezService.previewRegisterContainer).toHaveBeenCalledWith(expect.objectContaining({registerRequest: request}))
    })
})
