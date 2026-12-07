import {QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {afterEach, describe, expect, it, vi} from "vitest"

import type {DockerContainer, OnboardingCandidate} from "@/app/api/velez"
import {queryClient} from "@/app/queryClient.ts"
import OnboardVcnNetworkDialog from "@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.tsx"
import {networksService} from "@/processes/api/networks.ts"
import {serviceService} from "@/processes/api/service.ts"
import {vcnService} from "@/processes/api/vcn.ts"
import {FetchContainer} from "@/processes/api/velez.ts"
import {useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"

vi.mock("@/processes/api/networks.ts", () => ({networksService: {getStatus: vi.fn()}}))
vi.mock("@/processes/api/service.ts", () => ({serviceService: {listOnboardingCandidates: vi.fn()}}))
vi.mock("@/processes/api/vcn.ts", () => ({vcnService: {createNetwork: vi.fn()}}))
vi.mock("@/processes/api/velez.ts", () => ({FetchContainer: vi.fn()}))

const candidate: OnboardingCandidate = {
    containerId: "headscale-id",
    containerName: "vpn",
    nodeName: "VelezSingleNode",
    environment: "production",
    serviceType: "headscale",
}
const container: DockerContainer = {
    ports: [{servicePortNumber: 9090, exposedTo: 9090}, {servicePortNumber: 8080, exposedTo: 18081}],
}

function CandidatesObserver() {
    useListOnboardingCandidatesQuery()
    return null
}

function renderDialog(isClusterMode: boolean, selectedContainer = container) {
    vi.mocked(FetchContainer).mockResolvedValue(selectedContainer)
    vi.mocked(networksService.getStatus).mockResolvedValue({isClusterMode})
    vi.mocked(serviceService.listOnboardingCandidates).mockResolvedValue([candidate])
    vi.mocked(vcnService.createNetwork).mockResolvedValue({})
    render(
        <QueryClientProvider client={queryClient}>
            <CandidatesObserver/>
            <OnboardVcnNetworkDialog candidate={candidate} onClose={vi.fn()}/>
        </QueryClientProvider>,
    )
}

function fillName() {
    fireEvent.change(screen.getByRole("textbox", {name: "Network name"}), {target: {value: "office-vpn"}})
}

afterEach(() => {
    queryClient.clear()
    vi.resetAllMocks()
})

describe("Onboard VCN network", () => {
    it("prefills the Headscale URL from the published HTTP port and allows edits", async () => {
        renderDialog(false)

        const input = screen.getByRole("textbox", {name: "Headscale URL"})
        await waitFor(() => expect(input).toHaveValue(`http://${window.location.hostname}:18081`))
        expect(FetchContainer).toHaveBeenCalledWith("headscale-id", "production")
        fireEvent.change(input, {target: {value: "https://vpn.example.com"}})
        expect(input).toHaveValue("https://vpn.example.com")
        expect(screen.queryByRole("textbox", {name: /container name/i})).not.toBeInTheDocument()
    })

    it("requires a name and a URL when no Headscale HTTP port is published", async () => {
        renderDialog(true, {ports: [{servicePortNumber: 8080}, {servicePortNumber: 9090, exposedTo: 9090}]})

        const submit = screen.getByRole("button", {name: "Onboard"})
        await waitFor(() => expect(submit).toBeEnabled())
        expect(screen.getByRole("textbox", {name: "Network name"})).toHaveValue("vpn")
        fireEvent.change(screen.getByRole("textbox", {name: "Network name"}), {target: {value: ""}})
        fireEvent.click(submit)

        expect(screen.getByRole("textbox", {name: "Headscale URL"})).toHaveValue("")
        expect(screen.getByText("Network name is required.")).toBeInTheDocument()
        expect(screen.getByText("Headscale URL is required.")).toBeInTheDocument()
        expect(vcnService.createNetwork).not.toHaveBeenCalled()
    })

    it("requires confirmation before submitting in single-node mode", async () => {
        renderDialog(false)
        fillName()

        const confirm = await screen.findByRole("checkbox", {name: /Recreate this container/})
        const submit = screen.getByRole("button", {name: "Onboard"})
        expect(submit).toBeDisabled()
        fireEvent.click(submit)
        expect(vcnService.createNetwork).not.toHaveBeenCalled()

        fireEvent.click(confirm)
        fireEvent.click(submit)

        expect(await screen.findByText("Network office-vpn created.")).toBeInTheDocument()
        expect(vcnService.createNetwork).toHaveBeenCalledWith({
            name: "office-vpn",
            onboard: {containerId: "headscale-id", url: `http://${window.location.hostname}:18081`},
        })
    })

    it("shows a stale-candidate error inline and refetches available candidates", async () => {
        renderDialog(true)
        const staleMessage = "This container is no longer eligible for onboarding"
        vi.mocked(vcnService.createNetwork).mockRejectedValue(new Error(staleMessage))
        fillName()
        const input = screen.getByRole("textbox", {name: "Headscale URL"})
        await waitFor(() => expect(input).toHaveValue(`http://${window.location.hostname}:18081`))

        fireEvent.click(screen.getByRole("button", {name: "Onboard"}))

        expect(await screen.findByRole("alert")).toHaveTextContent(staleMessage)
        await waitFor(() => expect(serviceService.listOnboardingCandidates).toHaveBeenCalledTimes(2))
    })
})
