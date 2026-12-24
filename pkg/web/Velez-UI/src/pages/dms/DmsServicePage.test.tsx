import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {MemoryRouter, Route, Routes} from "react-router-dom"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {dmsService} from "@/processes/api/dms.ts"
import DmsServicePage from "@/pages/dms/DmsServicePage.tsx"

vi.mock("@/processes/api/dms.ts", () => ({dmsService: {
    getDmsInstance: vi.fn(), listDmsTokens: vi.fn(), listDmsZones: vi.fn(), listDmsRecords: vi.fn(),
    getDmsTokenCredentials: vi.fn(), deleteDmsRecord: vi.fn(), dropDmsInstance: vi.fn(),
    addDmsToken: vi.fn(), deleteDmsToken: vi.fn(), createDmsRecord: vi.fn(), updateDmsRecord: vi.fn(),
}}))

function renderPage() {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}, mutations: {retry: false}}})
    render(<QueryClientProvider client={client}><MemoryRouter initialEntries={["/service/dns"]}>
        <Routes><Route path="/service/:key" element={<DmsServicePage/>}/><Route path="/dms" element={<p>DMS list</p>}/></Routes>
        <Dialog/>
    </MemoryRouter></QueryClientProvider>)
}

beforeEach(() => {
    vi.mocked(dmsService.getDmsInstance).mockResolvedValue({instance: {name: "dns", engineType: "cloudflare"}})
    vi.mocked(dmsService.listDmsTokens).mockResolvedValue({tokens: [{id: "t1", maskedPreview: "****1234"}]})
    vi.mocked(dmsService.listDmsZones).mockResolvedValue({zones: [{id: "z1", name: "example.com"}]})
    vi.mocked(dmsService.listDmsRecords).mockResolvedValue({records: [{id: "r1", zoneId: "z1", type: "A", name: "app.example.com", content: "192.0.2.1"}]})
    vi.mocked(dmsService.getDmsTokenCredentials).mockResolvedValue({token: "secret-value"})
    vi.mocked(dmsService.deleteDmsRecord).mockResolvedValue({})
    vi.mocked(dmsService.createDmsRecord).mockResolvedValue({})
    vi.mocked(dmsService.dropDmsInstance).mockResolvedValue({})
})
afterEach(() => {
    useDialog.setState({children: null, IsClickOffClosesDialog: true})
    vi.resetAllMocks()
})

describe("DmsServicePage", () => {
    it("shows masked tokens and reveals a secret only on request", async () => {
        renderPage()
        expect(await screen.findByRole("heading", {name: "dns"})).toBeInTheDocument()
        expect(await screen.findByText("****1234")).toBeInTheDocument()
        expect(screen.queryByText("secret-value")).not.toBeInTheDocument()
        expect(screen.queryByRole("columnheader", {name: "Label"})).not.toBeInTheDocument()
        const tokenRow = screen.getByText("****1234").closest("tr")!
        fireEvent.click(within(tokenRow).getByRole("button", {name: "Open menu"}))
        expect(screen.getAllByRole("button", {name: "Reveal"})).toHaveLength(1)
        fireEvent.click(screen.getByRole("button", {name: "Reveal"}))
        expect(await screen.findByText("secret-value")).toBeInTheDocument()
        expect(dmsService.getDmsTokenCredentials).toHaveBeenCalledWith({instanceName: "dns", tokenId: "t1"})
        expect(screen.queryByText("Label (optional)")).not.toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Add token"}))
        const dialog = await screen.findByRole("dialog")
        expect(within(dialog).getByRole("button", {name: "Ping token"})).toBeInTheDocument()
        expect(within(dialog).queryByText("Label (optional)")).not.toBeInTheDocument()
    })
    it("confirms record deletion", async () => {
        renderPage()
        fireEvent.click(await screen.findByRole("tab", {name: "Zones & DNS"}))
        expect(screen.queryByRole("tab", {name: "Assign domain"})).not.toBeInTheDocument()
        expect(await screen.findByText("app.example.com")).toBeInTheDocument()
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
        const recordRow = screen.getByText("app.example.com").closest("tr")!
        fireEvent.click(within(recordRow).getByRole("button", {name: "Open menu"}))
        fireEvent.click(screen.getByRole("button", {name: "Delete"}))
        expect(dmsService.deleteDmsRecord).not.toHaveBeenCalled()
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", {name: "Delete"}))
        await waitFor(() => expect(dmsService.deleteDmsRecord).toHaveBeenCalledWith({instanceName: "dns", zoneId: "z1", recordId: "r1"}))
    })
    it("creates a DNS record via the table plus dialog", async () => {
        renderPage()
        fireEvent.click(await screen.findByRole("tab", {name: "Zones & DNS"}))
        await screen.findByText("app.example.com")
        fireEvent.click(screen.getByRole("button", {name: "Create record"}))
        const dialog = await screen.findByRole("dialog")
        const boxes = within(dialog).getAllByRole("textbox")
        fireEvent.change(boxes[0], {target: {value: "new.example.com"}})
        fireEvent.change(boxes[1], {target: {value: "192.0.2.2"}})
        fireEvent.click(within(dialog).getByRole("button", {name: "Create record"}))
        await waitFor(() => expect(dmsService.createDmsRecord).toHaveBeenCalledWith({instanceName: "dns", zoneId: "z1", type: "A", name: "new.example.com", content: "192.0.2.2", ttl: 1, proxied: false}))
        await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument())
    })
    it("explains provider records are kept and navigates after drop", async () => {
        renderPage()
        fireEvent.click(await screen.findByRole("button", {name: "Drop"}))
        const dialog = screen.getByRole("dialog")
        expect(within(dialog).getByText(/DNS records already created at the provider are kept/i)).toBeInTheDocument()
        fireEvent.click(within(dialog).getByRole("button", {name: "Drop"}))
        expect(await screen.findByText("DMS list")).toBeInTheDocument()
        expect(dmsService.dropDmsInstance).toHaveBeenCalledWith({name: "dns"})
    })
})
