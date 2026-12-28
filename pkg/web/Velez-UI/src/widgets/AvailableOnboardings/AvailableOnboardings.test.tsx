import {QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import type {DockerContainer, OnboardingCandidate} from "@/app/api/velez"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {queryClient} from "@/app/queryClient.ts"
import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import {useOnboardingNetworkLookup} from "@/processes/onboarding/useOnboardingNetworkLookup.ts"
import {serviceService} from "@/processes/api/service.ts"
import {FetchContainer} from "@/processes/api/velez.ts"

vi.mock("@/processes/onboarding/useOnboardingNetworkLookup.ts", () => ({useOnboardingNetworkLookup: vi.fn()}))
vi.mock("@/dialogs/CreateServiceDialog/openOnboardDialog.tsx", () => ({openOnboardDialog: vi.fn()}))
vi.mock("@/processes/api/service.ts", () => ({serviceService: {listOnboardingCandidates: vi.fn()}}))
vi.mock("@/processes/api/velez.ts", () => ({FetchContainer: vi.fn()}))

const postgres: OnboardingCandidate = {
    containerId: "123456789abc123456789abc",
    containerName: "database",
    image: "postgres:17",
    nodeName: "node-1",
    environment: "production",
    serviceType: "postgres",
}

function renderOnboardings(candidates: OnboardingCandidate[] = [postgres], search = "") {
    vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue(candidates)
    render(
        <QueryClientProvider client={queryClient}>
            <AvailableOnboardings search={search}/>
            <Dialog/>
        </QueryClientProvider>,
    )
}

beforeEach(() => {
    vi.mocked(useOnboardingNetworkLookup).mockReturnValue({
        candidateFor: () => undefined, sidecarNamesFor: () => [], sidecarContainersFor: () => [],
        networkOwnerNameFor: () => undefined,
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

    it("shows CouchDB candidates on Services and opens the full wizard", async () => {
        const couchdb = {...postgres, containerId: "couchdb-id", containerName: "couchdb", serviceType: "couchdb"}
        const container: DockerContainer = {id: "couchdb-id", name: "couchdb"}
        vi.mocked(FetchContainer).mockResolvedValue(container)
        renderOnboardings([couchdb])

        const row = await screen.findByRole("article")
        expect(within(row).getByText("couchdb")).toBeInTheDocument()
        fireEvent.click(within(row).getByRole("button", {name: "Onboard"}))

        await waitFor(() => expect(openOnboardDialog).toHaveBeenCalledWith(container, []))
        expect(FetchContainer).toHaveBeenCalledWith("couchdb-id")
    })

    it("highlights sidecars alongside a candidate onboarding action", async () => {
        vi.mocked(useOnboardingNetworkLookup).mockReturnValue({
            candidateFor: () => undefined,
            sidecarNamesFor: id => id === "couchdb-id" ? ["obsidian-couchdb-ts"] : [],
            sidecarContainersFor: () => [], networkOwnerNameFor: () => undefined,
        })
        renderOnboardings([{...postgres, containerId: "couchdb-id", serviceType: "couchdb"}])
        const row = await screen.findByRole("article")
        expect(within(row).getByText(/obsidian-couchdb-ts.*onboarded together/)).toBeInTheDocument()
        expect(within(row).getByRole("button", {name: "Onboard"})).toBeInTheDocument()
    })

    it("shows image, node and short IDs for duplicate names without environment", async () => {
        const duplicate = {...postgres, containerId: "abcdef123456abcdef", nodeName: "node-2", environment: "staging"}
        renderOnboardings([postgres, duplicate])

        const [first, second] = await screen.findAllByRole("article")
        expect(within(first).getByText("database")).toBeInTheDocument()
        expect(within(first).getByText("postgres:17")).toBeInTheDocument()
        expect(within(first).getByText("Node node-1 · ID 123456789abc")).toBeInTheDocument()
        expect(within(second).getByText("Node node-2 · ID abcdef123456")).toBeInTheDocument()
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

    it("fetches the full container before opening the wizard", async () => {
        const container: DockerContainer = {id: postgres.containerId, name: "database", env: {PGDATA: "/data"}}
        const lookup = Promise.withResolvers<DockerContainer>()
        vi.mocked(FetchContainer).mockReturnValue(lookup.promise)
        renderOnboardings()

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))

        expect(await screen.findByRole("button", {name: "Loading container…"})).toBeDisabled()
        expect(FetchContainer).toHaveBeenCalledWith(postgres.containerId)
        expect(openOnboardDialog).not.toHaveBeenCalled()

        lookup.resolve(container)
        await waitFor(() => expect(openOnboardDialog).toHaveBeenCalledWith(container, []))
    })

    it("shows an inline error when the container lookup fails", async () => {
        vi.mocked(FetchContainer).mockRejectedValue(new Error("Container not found"))
        renderOnboardings()

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))

        expect(await screen.findByRole("alert")).toHaveTextContent("Could not load container.")
        expect(openOnboardDialog).not.toHaveBeenCalled()
    })

    it("opens the full wizard for WebServer candidates on Services too", async () => {
        const webServer = {...postgres, containerName: "proxy", image: "nginx:stable", serviceType: "webserver"}
        const container: DockerContainer = {id: webServer.containerId, name: "proxy"}
        vi.mocked(FetchContainer).mockResolvedValue(container)
        renderOnboardings([webServer])

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))

        await waitFor(() => expect(openOnboardDialog).toHaveBeenCalledWith(container, []))
    })

    it("caps visible candidates at two and expands the rest through the accordion", async () => {
        const list = [1, 2, 3, 4, 5].map(i => ({...postgres, containerId: `c-${i}`, containerName: `db-${i}`}))
        renderOnboardings(list)

        await screen.findByText("db-1")
        expect(screen.getAllByRole("article")).toHaveLength(2)
        const toggle = screen.getByRole("button", {name: /Show all \(5\)/})
        expect(toggle).toHaveAttribute("aria-expanded", "false")

        fireEvent.click(toggle)
        expect(toggle).toHaveAttribute("aria-expanded", "true")
        await waitFor(() => expect(screen.getAllByRole("article")).toHaveLength(5))

        fireEvent.click(screen.getByRole("button", {name: "Show less"}))
        await waitFor(() => expect(screen.getAllByRole("article")).toHaveLength(2))
    })

    it("filters candidates by search and shows all matches immediately", async () => {
        const list = [
            {...postgres, containerId: "c-1", containerName: "pg-alpha"},
            {...postgres, containerId: "c-2", containerName: "pg-beta"},
            {...postgres, containerId: "c-3", containerName: "pg-gamma"},
            {...postgres, containerId: "c-4", containerName: "redis-one", image: "redis:7"},
        ]
        renderOnboardings(list, "pg-")

        await waitFor(() => expect(screen.getAllByRole("article")).toHaveLength(3))
        expect(screen.queryByText("redis-one")).not.toBeInTheDocument()
        expect(screen.queryByRole("button", {name: /Show all/})).not.toBeInTheDocument()
    })
})
