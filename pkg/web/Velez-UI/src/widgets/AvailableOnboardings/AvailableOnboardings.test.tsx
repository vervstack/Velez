import {QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import type {DockerContainer, OnboardingCandidate} from "@/app/api/velez"
// eslint-disable-next-line @typescript-eslint/no-restricted-imports -- Task stream status enum only
import {TaskStatusStatus} from "@/app/api/velez/tasks.pb.ts"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {queryClient} from "@/app/queryClient.ts"
import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import {openOnboardCouchdbInstanceDialog} from "@/dialogs/OnboardCouchdbInstanceDialog/OnboardCouchdbInstanceDialog.tsx"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import {useOnboardingNetworkLookup} from "@/processes/onboarding/useOnboardingNetworkLookup.ts"
import {serviceService} from "@/processes/api/service.ts"
import {WatchTaskStream} from "@/processes/api/tasks.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {webServerService} from "@/processes/api/webserver.ts"

vi.mock("@/processes/onboarding/useOnboardingNetworkLookup.ts", () => ({useOnboardingNetworkLookup: vi.fn()}))
vi.mock("@/dialogs/CreateServiceDialog/openOnboardDialog.tsx", () => ({openOnboardDialog: vi.fn()}))
vi.mock("@/dialogs/OnboardCouchdbInstanceDialog/OnboardCouchdbInstanceDialog.tsx", () => ({openOnboardCouchdbInstanceDialog: vi.fn()}))
vi.mock("@/processes/api/service.ts", () => ({serviceService: {listOnboardingCandidates: vi.fn()}}))
vi.mock("@/processes/api/tasks.ts", () => ({WatchTaskStream: vi.fn()}))
vi.mock("@/processes/api/velez.ts", () => ({FetchContainer: vi.fn()}))
vi.mock("@/processes/api/webserver.ts", () => ({
    webServerService: {onboardWebServer: vi.fn(), getOnboardPreview: vi.fn()},
}))

const postgres: OnboardingCandidate = {
    containerId: "123456789abc123456789abc",
    containerName: "database",
    image: "postgres:17",
    nodeName: "node-1",
    environment: "production",
    serviceType: "postgres",
}

function renderOnboardings(candidates: OnboardingCandidate[] = [postgres]) {
    vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue(candidates)
    render(
        <QueryClientProvider client={queryClient}>
            <AvailableOnboardings/>
            <Dialog/>
        </QueryClientProvider>,
    )
}

beforeEach(() => {
    vi.mocked(useOnboardingNetworkLookup).mockReturnValue({
        candidateFor: () => undefined, sidecarNamesFor: () => [], networkOwnerNameFor: () => undefined,
    })
})

afterEach(() => {
    queryClient.clear()
    useDialog.getState().CloseDialog()
    useToaster.getState().dismiss("Error")
    vi.resetAllMocks()
})

describe("AvailableOnboardings", () => {
    it("hides the section when there are no candidates", async () => {
        renderOnboardings([])

        await waitFor(() => {
            expect(screen.queryByRole("region", {name: "Available onboardings"})).not.toBeInTheDocument()
        })
        expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(1)
    })

    it("includes Headscale and excludes S3 candidates from Services", async () => {
        const headscale = {...postgres, containerId: "headscale-id", containerName: "vpn", serviceType: "headscale"}
        const s3 = {...postgres, containerId: "s3-id", containerName: "garage", serviceType: "s3"}
        renderOnboardings([postgres, headscale, s3])

        expect(await screen.findByText("database")).toBeInTheDocument()
        expect(screen.getByText("vpn")).toBeInTheDocument()
        expect(screen.queryByText("garage")).not.toBeInTheDocument()
        expect(screen.getAllByRole("article")).toHaveLength(2)
    })

    it("shows CouchDB candidates on Services and opens their onboarding dialog", async () => {
        const couchdb = {...postgres, containerId: "couchdb-id", containerName: "couchdb", serviceType: "couchdb"}
        renderOnboardings([couchdb])

        const row = await screen.findByRole("article")
        expect(within(row).getByText("couchdb")).toBeInTheDocument()
        fireEvent.click(within(row).getByRole("button", {name: "Onboard"}))

        expect(openOnboardCouchdbInstanceDialog).toHaveBeenCalledWith(couchdb)
    })

    it("highlights sidecars alongside a candidate onboarding action", async () => {
        vi.mocked(useOnboardingNetworkLookup).mockReturnValue({
            candidateFor: () => undefined,
            sidecarNamesFor: id => id === "couchdb-id" ? ["obsidian-couchdb-ts"] : [],
            networkOwnerNameFor: () => undefined,
        })
        renderOnboardings([{...postgres, containerId: "couchdb-id", serviceType: "couchdb"}])
        const row = await screen.findByRole("article")
        expect(within(row).getByText(/obsidian-couchdb-ts.*onboarded together/)).toBeInTheDocument()
        expect(within(row).getByRole("button", {name: "Onboard"})).toBeInTheDocument()
    })

    it("shows image, node, environment and short IDs for duplicate names", async () => {
        const duplicate = {...postgres, containerId: "abcdef123456abcdef", nodeName: "node-2", environment: "staging"}
        renderOnboardings([postgres, duplicate])

        const [first, second] = await screen.findAllByRole("article")
        expect(within(first).getByText("database")).toBeInTheDocument()
        expect(within(first).getByText("postgres:17")).toBeInTheDocument()
        expect(within(first).getByText("Node node-1 · Environment production · ID 123456789abc")).toBeInTheDocument()
        expect(within(second).getByText("Node node-2 · Environment staging · ID abcdef123456")).toBeInTheDocument()
    })

    it("refetches when Refresh is clicked", async () => {
        renderOnboardings()
        await screen.findByText("database")

        fireEvent.click(screen.getByRole("button", {name: "Refresh"}))

        await waitFor(() => expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(2))
    })

    it("retries when candidate discovery fails", async () => {
        vi.mocked(serviceService.listOnboardingCandidates).mockRejectedValueOnce(new Error("Unavailable"))
        renderOnboardings()

        expect(await screen.findByText("Failed to load available onboardings.")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Retry"}))

        expect(await screen.findByText("database")).toBeInTheDocument()
    })

    it("fetches the full container in the candidate environment before opening the wizard", async () => {
        const container: DockerContainer = {id: postgres.containerId, name: "database", env: {PGDATA: "/data"}}
        const lookup = Promise.withResolvers<DockerContainer>()
        vi.mocked(FetchContainer).mockReturnValue(lookup.promise)
        renderOnboardings()

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))

        expect(await screen.findByRole("button", {name: "Loading container…"})).toBeDisabled()
        expect(FetchContainer).toHaveBeenCalledWith(postgres.containerId, "production")
        expect(openOnboardDialog).not.toHaveBeenCalled()

        lookup.resolve(container)
        await waitFor(() => expect(openOnboardDialog).toHaveBeenCalledWith(container, [], "production"))
    })

    it("shows an inline error when the container lookup fails", async () => {
        vi.mocked(FetchContainer).mockRejectedValue(new Error("Container not found"))
        renderOnboardings()

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))

        expect(await screen.findByRole("alert")).toHaveTextContent("Could not load container.")
        expect(openOnboardDialog).not.toHaveBeenCalled()
    })

    it("prefills WebServer onboarding and refetches when the onboarding task reports a stale candidate", async () => {
        const staleMessage = "This container is no longer eligible for onboarding"
        const webServer = {...postgres, containerName: "proxy", image: "nginx:stable", serviceType: "webserver"}
        vi.mocked(webServerService.getOnboardPreview).mockResolvedValue({blocks: []})
        vi.mocked(webServerService.onboardWebServer).mockResolvedValue({entityId: "proxy", action: "onboard_webserver"})
        vi.mocked(WatchTaskStream).mockImplementation(async function failOnboarding(_request, onStatus) {
            onStatus({status: TaskStatusStatus.FAILED, error: staleMessage})
        })
        renderOnboardings([webServer])

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))
        vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue([])

        // Details step is pre-filled from the candidate.
        expect(await screen.findByText("Environment production", {exact: false, selector: "p"})).toBeInTheDocument()
        expect(screen.queryByText("Docker container name", {selector: "label"})).not.toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Next"}))
        fireEvent.click(screen.getByRole("button", {name: "Next"}))

        // Review step shows the diff panes and carries the restart choice.
        expect(await screen.findByText("Container JSON")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("switch"))
        // The candidate row behind the dialog also has an "Onboard" button - use the wizard footer one.
        const onboardButtons = screen.getAllByRole("button", {name: "Onboard"})
        fireEvent.click(onboardButtons[onboardButtons.length - 1])

        expect(await screen.findByText(staleMessage)).toBeInTheDocument()
        expect(FetchContainer).not.toHaveBeenCalled()
        expect(webServerService.onboardWebServer).toHaveBeenCalledWith({
            containerName: "proxy",
            name: "proxy",
            environment: "production",
            restartNow: true,
            livenessProbe: undefined,
            readinessProbe: undefined,
        })
        await waitFor(() => {
            expect(screen.queryByRole("region", {name: "Available onboardings"})).not.toBeInTheDocument()
        })
        expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(2)
    })
})
