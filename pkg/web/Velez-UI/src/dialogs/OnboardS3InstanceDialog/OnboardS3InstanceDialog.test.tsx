import {QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {afterEach, describe, expect, it, vi} from "vitest"

// eslint-disable-next-line @typescript-eslint/no-restricted-imports -- Task stream status enum only
import {TaskStatusStatus} from "@/app/api/velez"
import type {DockerContainer, OnboardingCandidate} from "@/app/api/velez"
import {queryClient} from "@/app/queryClient.ts"
import OnboardS3InstanceDialog from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.tsx"
import {networksService} from "@/processes/api/networks.ts"
import {s3Service} from "@/processes/api/s3aas.ts"
import {serviceService} from "@/processes/api/service.ts"
import {WatchTaskStream} from "@/processes/api/tasks.ts"
import {FetchContainer, velezService} from "@/processes/api/velez.ts"
import {useListS3InstancesQuery} from "@/processes/queries/s3.ts"
import {useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"

vi.mock("@/processes/api/networks.ts", () => ({networksService: {getStatus: vi.fn()}}))
vi.mock("@/processes/api/s3aas.ts", () => ({s3Service: {listS3Instances: vi.fn()}}))
vi.mock("@/processes/api/service.ts", () => ({serviceService: {listOnboardingCandidates: vi.fn()}}))
vi.mock("@/processes/api/tasks.ts", () => ({WatchTaskStream: vi.fn()}))
vi.mock("@/processes/api/velez.ts", () => ({
    FetchContainer: vi.fn(),
    velezService: {registerContainer: vi.fn()},
}))

const candidate: OnboardingCandidate = {
    containerId: "garage-id",
    containerName: "/Garage.Main",
    environment: "production",
    serviceType: "s3",
}
const container: DockerContainer = {env: {GARAGE_ADMIN_TOKEN: "existing-token"}}
const task = {entityId: "s3-garage-main/task-id", action: "register_container"}

function ListObservers() {
    useListOnboardingCandidatesQuery()
    useListS3InstancesQuery()
    return null
}

function renderDialog(isClusterMode: boolean, selectedContainer = container) {
    vi.mocked(FetchContainer).mockResolvedValue(selectedContainer)
    vi.mocked(networksService.getStatus).mockResolvedValue({isClusterMode})
    vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue([candidate])
    vi.mocked(s3Service.listS3Instances).mockResolvedValue({instances: []})
    vi.mocked(velezService.registerContainer).mockResolvedValue(task)
    vi.mocked(WatchTaskStream).mockImplementation(async function finishTask(_request, onStatus) {
        onStatus({status: TaskStatusStatus.DONE})
    })
    render(
        <QueryClientProvider client={queryClient}>
            <ListObservers/>
            <OnboardS3InstanceDialog candidate={candidate} onClose={vi.fn()}/>
        </QueryClientProvider>,
    )
}

afterEach(() => {
    queryClient.clear()
    vi.resetAllMocks()
})

describe("Onboard S3 instance", () => {
    it("prefills an editable sanitized name and omits the token when the container already has one", async () => {
        renderDialog(true)
        const name = screen.getByRole("textbox", {name: "Instance name"})
        const submit = screen.getByRole("button", {name: "Onboard"})

        await waitFor(() => expect(submit).toBeEnabled())
        expect(FetchContainer).toHaveBeenCalledWith("garage-id", "production")
        expect(name).toHaveValue("garage-main")
        expect(screen.queryByLabelText("Admin token")).not.toBeInTheDocument()

        fireEvent.change(name, {target: {value: ""}})
        fireEvent.click(submit)
        expect(screen.getByText("Instance name is required.")).toBeInTheDocument()
        expect(velezService.registerContainer).not.toHaveBeenCalled()

        fireEvent.change(name, {target: {value: "archive"}})
        fireEvent.click(submit)
        expect(await screen.findByText("S3 instance archive onboarded.")).toBeInTheDocument()
        expect(velezService.registerContainer).toHaveBeenCalledWith({
            containerId: "garage-id",
            environment: "production",
            s3: {instanceName: "archive"},
        })
    })

    it("requires a password-style token when the container has none", async () => {
        renderDialog(true, {env: {}})
        const token = await screen.findByLabelText("Admin token")
        const submit = screen.getByRole("button", {name: "Onboard"})

        expect(token).toHaveAttribute("type", "password")
        await waitFor(() => expect(submit).toBeEnabled())
        fireEvent.click(submit)
        expect(screen.getByText("Admin token is required.")).toBeInTheDocument()
        expect(velezService.registerContainer).not.toHaveBeenCalled()

        fireEvent.change(token, {target: {value: "manual-token"}})
        fireEvent.click(submit)
        expect(await screen.findByText("S3 instance garage-main onboarded.")).toBeInTheDocument()
        expect(velezService.registerContainer).toHaveBeenCalledWith({
            containerId: "garage-id",
            environment: "production",
            s3: {instanceName: "garage-main", adminToken: "manual-token"},
        })
    })

    it("requires single-node confirmation and refreshes the lists only after task completion", async () => {
        renderDialog(false)
        const completion = Promise.withResolvers<void>()
        vi.mocked(WatchTaskStream).mockImplementation(async function runTask(_request, onStatus) {
            onStatus({status: TaskStatusStatus.RUNNING})
            await completion.promise
            onStatus({status: TaskStatusStatus.DONE})
        })

        const confirm = await screen.findByRole("checkbox", {name: /Recreate this container/})
        const submit = screen.getByRole("button", {name: "Onboard"})
        expect(submit).toBeDisabled()
        fireEvent.click(submit)
        expect(velezService.registerContainer).not.toHaveBeenCalled()

        fireEvent.click(confirm)
        await waitFor(() => expect(submit).toBeEnabled())
        fireEvent.click(submit)
        expect(await screen.findByText("Onboarding garage-main…")).toBeInTheDocument()
        await waitFor(() => expect(WatchTaskStream).toHaveBeenCalledWith(task, expect.any(Function)))
        expect(s3Service.listS3Instances).toHaveBeenCalledTimes(1)
        expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(1)

        completion.resolve()
        expect(await screen.findByRole("button", {name: "Done"})).toBeInTheDocument()
        await waitFor(() => expect(s3Service.listS3Instances).toHaveBeenCalledTimes(2))
        await waitFor(() => expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(2))
    })

    it("shows a stale task error inline and refetches available candidates", async () => {
        renderDialog(true)
        const staleMessage = "This container is no longer eligible for onboarding"
        vi.mocked(WatchTaskStream).mockImplementation(async function failTask(_request, onStatus) {
            onStatus({status: TaskStatusStatus.FAILED, error: staleMessage})
        })
        const submit = screen.getByRole("button", {name: "Onboard"})
        await waitFor(() => expect(submit).toBeEnabled())
        fireEvent.click(submit)

        expect(await screen.findByRole("alert")).toHaveTextContent(staleMessage)
        await waitFor(() => expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(2))
        expect(s3Service.listS3Instances).toHaveBeenCalledTimes(1)
    })

    it("keeps the form open with an inline error when registration fails", async () => {
        renderDialog(true)
        vi.mocked(velezService.registerContainer).mockRejectedValue(new Error("Could not reach Garage"))
        const submit = screen.getByRole("button", {name: "Onboard"})
        await waitFor(() => expect(submit).toBeEnabled())
        fireEvent.click(submit)

        expect(await screen.findByRole("alert")).toHaveTextContent("Could not reach Garage")
        expect(screen.getByRole("textbox", {name: "Instance name"})).toHaveValue("garage-main")
        expect(WatchTaskStream).not.toHaveBeenCalled()
    })

    it("keeps the dialog open when the task stream ends before a terminal update", async () => {
        renderDialog(true)
        vi.mocked(WatchTaskStream).mockResolvedValue(undefined)
        const submit = screen.getByRole("button", {name: "Onboard"})
        await waitFor(() => expect(submit).toBeEnabled())
        fireEvent.click(submit)

        expect(await screen.findByRole("alert")).toHaveTextContent("S3 onboarding ended before completion")
        expect(s3Service.listS3Instances).toHaveBeenCalledTimes(1)
    })
})
