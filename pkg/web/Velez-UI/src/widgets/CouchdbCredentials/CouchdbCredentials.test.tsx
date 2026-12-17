import {expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import CouchdbCredentials from "./CouchdbCredentials.tsx"

const credentials = vi.fn().mockResolvedValue({adminUsername: "admin", adminPassword: "secret", internalUrl: "http://db:5984", fauxtonUrl: "http://db:5984/_utils"})
vi.mock("@/processes/api/couchdbaas.ts", () => ({couchdbService: {credentials: (name: string) => credentials(name)}}))

it("loads credentials on request and keeps the password masked until revealed", async () => {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    render(<QueryClientProvider client={client}><CouchdbCredentials instanceName="couchdb_db"/></QueryClientProvider>)
    expect(credentials).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText("Load credentials"))
    await waitFor(() => expect(screen.getByText("••••••••••••")).toBeInTheDocument())
    expect(screen.queryByText("secret")).not.toBeInTheDocument()
    fireEvent.click(screen.getByText("Reveal"))
    expect(screen.getByText("secret")).toBeInTheDocument()
    expect(screen.queryByText("VPN URL")).not.toBeInTheDocument()
    expect(screen.queryByRole("link", {name: /Fauxton \(VPN\)/})).not.toBeInTheDocument()
    expect(screen.getByRole("link", {name: /Fauxton/})).toHaveAttribute("href", "http://db:5984/_utils")
})


it("shows VPN credentials when available", async () => {
    credentials.mockResolvedValueOnce({adminUsername: "admin", adminPassword: "secret", internalUrl: "http://db:5984", vpnUrl: "http://100.64.0.1:5984", vpnFauxtonUrl: "http://100.64.0.1:5984/_utils"})
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    render(<QueryClientProvider client={client}><CouchdbCredentials instanceName="couchdb_vpn"/></QueryClientProvider>)
    fireEvent.click(screen.getByText("Load credentials"))
    expect(await screen.findByText("VPN URL")).toBeInTheDocument()
    expect(screen.getByText("http://100.64.0.1:5984")).toBeInTheDocument()
    expect(screen.getByRole("link", {name: "Open Fauxton (VPN) ↗"})).toHaveAttribute("href", "http://100.64.0.1:5984/_utils")
})
