import {QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import {afterEach, describe, expect, it, vi} from "vitest"

import type {OnboardingCandidate} from "@/app/api/velez"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {queryClient} from "@/app/queryClient.ts"
import VervClosedNetworkPage from "@/pages/vcn/VervClosedNetworkPage.tsx"
import {networksService} from "@/processes/api/networks.ts"
import {serviceService} from "@/processes/api/service.ts"
import {vcnService} from "@/processes/api/vcn.ts"
import {FetchContainer} from "@/processes/api/velez.ts"

vi.mock("@/processes/api/networks.ts", () => ({networksService: {getStatus: vi.fn()}}))
vi.mock("@/processes/api/service.ts", () => ({serviceService: {listOnboardingCandidates: vi.fn()}}))
vi.mock("@/processes/api/vcn.ts", () => ({vcnService: {
    listNetworks: vi.fn(),
    createNetwork: vi.fn(),
    getNetwork: vi.fn(),
}}))
vi.mock("@/processes/api/velez.ts", () => ({FetchContainer: vi.fn()}))

const headscale: OnboardingCandidate = {
    containerId: "headscale-id",
    containerName: "vpn",
    image: "headscale/headscale:latest",
    nodeName: "node-1",
    environment: "production",
    serviceType: "headscale",
}
const postgres: OnboardingCandidate = {
    containerId: "postgres-id",
    containerName: "database",
    serviceType: "postgres",
}

function renderPage(candidates: OnboardingCandidate[]) {
    vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue(candidates)
    vi.mocked(vcnService.listNetworks).mockResolvedValue({networks: []})
    render(
        <QueryClientProvider client={queryClient}>
            <MemoryRouter initialEntries={["/vcn"]}>
                <VervClosedNetworkPage/>
                <Dialog/>
            </MemoryRouter>
        </QueryClientProvider>,
    )
}

afterEach(() => {
    queryClient.clear()
    useDialog.getState().CloseDialog()
    vi.resetAllMocks()
})

describe("VCN available onboardings", () => {
    it("shows only Headscale candidates", async () => {
        renderPage([headscale, postgres])

        const section = await screen.findByRole("region", {name: "Available onboardings"})
        expect(await within(section).findByText("vpn")).toBeInTheDocument()
        expect(within(section).getByText("headscale/headscale:latest")).toBeInTheDocument()
        expect(within(section).getByText("Node node-1 · Environment production")).toBeInTheDocument()
        expect(within(section).queryByText("database")).not.toBeInTheDocument()
    })

    it("hides the section when there are no Headscale candidates", async () => {
        renderPage([postgres])

        await waitFor(() => {
            expect(serviceService.listOnboardingCandidates).toHaveBeenCalledOnce()
            expect(screen.queryByRole("region", {name: "Available onboardings"})).not.toBeInTheDocument()
        })
    })

    it("refreshes the network list after onboarding", async () => {
        const network = {id: "vpn-id", name: "office-vpn"}
        vi.mocked(networksService.getStatus).mockResolvedValue({isClusterMode: true})
        vi.mocked(FetchContainer).mockResolvedValue({ports: [{servicePortNumber: 8080, exposedTo: 8081}]})
        vi.mocked(vcnService.getNetwork).mockResolvedValue({network})
        vi.mocked(vcnService.createNetwork).mockImplementation(async function createNetwork() {
            vi.mocked(vcnService.listNetworks).mockResolvedValue({networks: [network]})
            vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue([])
            return {network}
        })
        renderPage([headscale])

        fireEvent.click(await screen.findByRole("button", {name: "Onboard"}))
        await waitFor(() => expect(screen.getByRole("textbox", {name: "Headscale URL"}))
            .toHaveValue("http://node-1:8081"))
        fireEvent.change(screen.getByRole("textbox", {name: "Network name"}), {target: {value: "office-vpn"}})
        const dialog = screen.getByRole("dialog", {name: "Onboard Headscale"})
        fireEvent.click(within(dialog).getByRole("button", {name: "Onboard"}))

        fireEvent.click(await screen.findByRole("button", {name: "Done"}))
        expect(await screen.findByRole("rowheader", {name: "office-vpn"})).toBeInTheDocument()
        expect(screen.queryByRole("region", {name: "Available onboardings"})).not.toBeInTheDocument()
    })
})
