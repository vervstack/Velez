import {afterEach, describe, expect, it, vi} from "vitest"
import {useState} from "react"
import {render, screen, waitFor} from "@testing-library/react"

import {ServicePattern} from "@/app/api/velez"
import type {DockerContainer} from "@/app/api/velez"
import type {OnboardContext, OnboardFormState} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import {initialOnboardContext, isReviewReady} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"
import OnboardReviewScreen from "@/dialogs/CreateServiceDialog/screens/OnboardReviewScreen/OnboardReviewScreen.tsx"
import {runnersService} from "@/processes/api/runners.ts"

vi.mock("@/processes/api/runners.ts", () => ({runnersService: {validateRunnerCredentials: vi.fn()}}))
vi.mock("@/dialogs/CreateServiceDialog/components/NetworkGroupList/NetworkGroupList.tsx", () => ({
    default: () => null,
}))
vi.mock("@/dialogs/CreateServiceDialog/screens/RunnerAdoptScreen/RunnerAdoptScreen.tsx", () => ({
    default: ({onFormChange}: { onFormChange(form: OnboardFormState): void }) => (
        <button onClick={() => onFormChange(githubRunnerForm)}>fill github form</button>
    ),
}))
vi.mock("@/dialogs/CreateServiceDialog/screens/GenericAdoptScreen/GenericAdoptScreen.tsx", () => ({
    default: () => null,
}))
vi.mock("@/dialogs/CreateServiceDialog/screens/PostgresAdoptScreen/PostgresAdoptScreen.tsx", () => ({
    default: () => null,
}))
vi.mock("@/dialogs/CreateServiceDialog/screens/RegistryAdoptScreen/RegistryAdoptScreen.tsx", () => ({
    default: () => null,
}))

const githubRunnerForm: OnboardFormState = {
    request: {
        runner: {
            provider: "GITHUB",
            scope: "REPO",
            target: "owner/repo",
            accessToken: "AAD2ephemeralRegistrationToken29",
        },
    } as never,
    isRecreating: false,
    hasPublishedPorts: false,
}

const container: DockerContainer = {
    id: "c1", name: "runner", suggestedPattern: ServicePattern.SERVICE_PATTERN_GITHUB_RUNNER,
}

function renderReviewScreen() {
    const updateContext = vi.fn()

    function Harness() {
        const [context, setContext] = useState<OnboardContext>({
            ...initialOnboardContext(container, []),
            screen: "githubRunner",
        })

        function handleUpdate(partial: Partial<OnboardContext>) {
            updateContext(partial)
            setContext((prev) => ({...prev, ...partial}))
        }

        return <OnboardReviewScreen {...context} updateContext={handleUpdate}/>
    }

    render(<Harness/>)

    return {updateContext}
}

function lastFormOf(updateContext: ReturnType<typeof vi.fn>): OnboardFormState {
    return updateContext.mock.calls.map((call) => call[0].form).filter(Boolean).at(-1) as OnboardFormState
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("OnboardReviewScreen github credentials pre-flight", () => {
    it("shows the rejection inline and keeps the wizard from advancing", async () => {
        vi.mocked(runnersService.validateRunnerCredentials).mockRejectedValue(
            new Error("token rejected by GitHub - use a personal access token, not the runner registration token"),
        )
        const {updateContext} = renderReviewScreen()

        screen.getByText("fill github form").click()

        expect(await screen.findByRole("alert")).toHaveTextContent("token rejected by GitHub")

        const form = lastFormOf(updateContext)
        expect(form.credentialsError).toContain("token rejected by GitHub")
        expect(isReviewReady({
            ...initialOnboardContext(container, []),
            form,
        })).toBe(false)
    })

    it("marks the credentials checked when GitHub accepts the token", async () => {
        vi.mocked(runnersService.validateRunnerCredentials).mockResolvedValue({})
        const {updateContext} = renderReviewScreen()

        screen.getByText("fill github form").click()

        await waitFor(() => {
            expect(lastFormOf(updateContext).credentialsChecked)
                .toBe(["REPO", "owner/repo", "AAD2ephemeralRegistrationToken29"].join("\n"))
        })

        expect(isReviewReady({
            ...initialOnboardContext(container, []),
            form: lastFormOf(updateContext),
        })).toBe(true)
        expect(runnersService.validateRunnerCredentials).toHaveBeenCalledWith({
            scope: "REPO",
            target: "owner/repo",
            github: {accessToken: "AAD2ephemeralRegistrationToken29"},
        })
    })
})
