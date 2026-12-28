import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {dmsService} from "@/processes/api/dms.ts"
import DmsPage from "@/pages/dms/DmsPage.tsx"

vi.mock("@/processes/api/dms.ts", () => ({dmsService: {
    listDmsInstances: vi.fn(), createDmsInstance: vi.fn(), addDmsToken: vi.fn(), pingDmsToken: vi.fn(),
}}))

function renderPage() {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}, mutations: {retry: false}}})
    render(<QueryClientProvider client={client}><MemoryRouter><DmsPage/><Dialog/></MemoryRouter></QueryClientProvider>)
}

beforeEach(() => {
    vi.mocked(dmsService.listDmsInstances).mockResolvedValue({instances: []})
    vi.mocked(dmsService.createDmsInstance).mockResolvedValue({})
    vi.mocked(dmsService.addDmsToken).mockResolvedValue({})
    vi.mocked(dmsService.pingDmsToken).mockResolvedValue({zones: [{name: "vervstack.ru"}]})
})
afterEach(() => {
    useDialog.setState({children: null, IsClickOffClosesDialog: true})
    vi.resetAllMocks()
})

describe("DmsPage", () => {
    it("renders bare names linked to the service key", async () => {
        vi.mocked(dmsService.listDmsInstances).mockResolvedValue({instances: [{name: "dns", serviceKey: "dms-dns"}]})
        renderPage()
        expect(await screen.findByRole("link", {name: "dns"})).toHaveAttribute("href", "/service/dms-dns")
    })

    it("shows an informative empty state", async () => {
        renderPage()
        expect(await screen.findByRole("button", {name: "Let's create your first DMS instance"})).toBeInTheDocument()
    })

    it("shows a retryable error", async () => {
        vi.mocked(dmsService.listDmsInstances).mockRejectedValue(new Error("unavailable"))
        renderPage()
        expect(await screen.findByText("Failed to load DMS instances.")).toBeInTheDocument()
    })

    it("requires a name and API token before creating an instance", async () => {
        renderPage()
        fireEvent.click(await screen.findByRole("button", {name: "Let's create your first DMS instance"}))
        const dialog = screen.getByRole("dialog")
        expect(within(dialog).getByText("Cloudflare API Token")).toBeInTheDocument()
        expect(within(dialog).queryByText("Token Label (optional)")).not.toBeInTheDocument()
        expect(within(dialog).queryByText("Cloudflare API Token (optional)")).not.toBeInTheDocument()
        expect(within(dialog).getByText(/Zone → DNS → Edit/)).toBeInTheDocument()
        fireEvent.click(within(dialog).getByRole("button", {name: "Create DMS"}))
        expect(within(dialog).getByText("Name is required")).toBeInTheDocument()
        fireEvent.change(within(dialog).getAllByRole("textbox")[0], {target: {value: " dns "}})
        fireEvent.click(within(dialog).getByRole("button", {name: "Create DMS"}))
        expect(within(dialog).getByText("API token is required")).toBeInTheDocument()
        expect(dmsService.createDmsInstance).not.toHaveBeenCalled()
        expect(dmsService.addDmsToken).not.toHaveBeenCalled()
    })

    it("checks a token without saving it", async () => {
        renderPage()
        fireEvent.click(await screen.findByRole("button", {name: "Let's create your first DMS instance"}))
        const dialog = screen.getByRole("dialog")
        fireEvent.change(dialog.querySelector('input[type="password"]')!, {target: {value: "secret"}})
        fireEvent.click(within(dialog).getByRole("button", {name: "Ping token"}))
        expect(await within(dialog).findByRole("status")).toHaveTextContent(/Token is valid/)
        expect(dmsService.pingDmsToken).toHaveBeenCalledWith({engineType: "cloudflare", token: "secret"})
        expect(dmsService.createDmsInstance).not.toHaveBeenCalled()
        expect(dmsService.addDmsToken).not.toHaveBeenCalled()
    })

    it("adds a token after creating the instance", async () => {
        renderPage()
        fireEvent.click(await screen.findByRole("button", {name: "Let's create your first DMS instance"}))
        const dialog = screen.getByRole("dialog")
        fireEvent.change(within(dialog).getAllByRole("textbox")[0], {target: {value: "dns"}})
        fireEvent.change(dialog.querySelector('input[type="password"]')!, {target: {value: "secret"}})
        fireEvent.click(within(dialog).getByRole("button", {name: "Create DMS"}))
        await waitFor(() => expect(dmsService.addDmsToken).toHaveBeenCalledWith({instanceName: "dns", engineType: "cloudflare", token: "secret"}))
        expect(vi.mocked(dmsService.createDmsInstance).mock.invocationCallOrder[0]).toBeLessThan(vi.mocked(dmsService.addDmsToken).mock.invocationCallOrder[0])
    })

    it("explains when token addition fails after creation", async () => {
        vi.mocked(dmsService.addDmsToken).mockRejectedValue(new Error("invalid token"))
        renderPage()
        fireEvent.click(await screen.findByRole("button", {name: "Let's create your first DMS instance"}))
        const dialog = screen.getByRole("dialog")
        fireEvent.change(within(dialog).getAllByRole("textbox")[0], {target: {value: "dns"}})
        fireEvent.change(dialog.querySelector('input[type="password"]')!, {target: {value: "bad"}})
        fireEvent.click(within(dialog).getByRole("button", {name: "Create DMS"}))
        expect(await within(dialog).findByText(/instance was created, but adding the token failed/)).toBeInTheDocument()
        expect(within(dialog).getByRole("button", {name: "Open instance"})).toBeInTheDocument()
    })
})
