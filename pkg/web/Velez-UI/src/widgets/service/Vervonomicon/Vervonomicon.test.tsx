import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {beforeEach, describe, expect, it, vi} from "vitest"

import Vervonomicon from "@/widgets/service/Vervonomicon/Vervonomicon.tsx"
import {serviceService} from "@/processes/api/service"

const catchGrpc = vi.fn()
vi.mock("@/app/hooks/environment/Environment", () => ({useEnvironmentStore: () => "production"}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({useToaster: () => ({catchGrpc})}))
vi.mock("@/processes/api/service", () => ({
    serviceService: {fetchVervonomicon: vi.fn(), buildVervonomicon: vi.fn()},
}))

const emptyDocs = {files: [], resolvedYaml: "", source: "", environment: "", resourceStatuses: []}

function renderVervonomicon() {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    render(<QueryClientProvider client={client}><Vervonomicon serviceName="app"/></QueryClientProvider>)
}

describe("Vervonomicon", () => {
    beforeEach(() => {
        vi.clearAllMocks()
        vi.mocked(serviceService.fetchVervonomicon).mockResolvedValue(emptyDocs)
    })

    it("builds and refetches the descriptor when the service has none", async () => {
        let finishBuild: () => void = () => {}
        vi.mocked(serviceService.buildVervonomicon).mockImplementation(() => new Promise(resolve => {
            finishBuild = () => resolve({})
        }))
        renderVervonomicon()
        fireEvent.click(await screen.findByRole("button", {name: "Build vervonomicon"}))
        await waitFor(() => expect(serviceService.buildVervonomicon).toHaveBeenCalledWith("app", "production"))
        expect((await screen.findByRole("button", {name: "Building…"})).hasAttribute("disabled")).toBe(true)
        vi.mocked(serviceService.fetchVervonomicon).mockResolvedValue({
            ...emptyDocs, files: [{path: ".verv/service.yaml", content: "name: app"}],
        })
        finishBuild()
        expect(await screen.findByText("name")).toBeTruthy()
        expect(serviceService.fetchVervonomicon).toHaveBeenCalledTimes(2)
        expect(screen.queryByRole("button", {name: "Build vervonomicon"})).toBeNull()
    })

    it("shows a toaster error when building fails", async () => {
        const error = new Error("Build failed")
        vi.mocked(serviceService.buildVervonomicon).mockRejectedValue(error)
        renderVervonomicon()
        fireEvent.click(await screen.findByRole("button", {name: "Build vervonomicon"}))
        await waitFor(() => expect(catchGrpc).toHaveBeenCalledWith(error))
        expect(await screen.findByRole("button", {name: "Build vervonomicon"})).toBeTruthy()
    })
})
