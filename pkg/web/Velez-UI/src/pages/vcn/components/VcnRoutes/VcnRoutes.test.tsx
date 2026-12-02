import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {afterEach, describe, expect, it, vi} from "vitest"

import {VcnApi, type VcnRoute} from "@/app/api/velez/verv_closed_network.pb.ts"
import VcnRoutes from "@/pages/vcn/components/VcnRoutes/VcnRoutes.tsx"

function renderRoutes() {
    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})

    return render(
        <QueryClientProvider client={queryClient}>
            <VcnRoutes networkId="network-1"/>
        </QueryClientProvider>,
    )
}

afterEach(() => {
    vi.restoreAllMocks()
})

describe("VcnRoutes", () => {
    it("lists routes for the network and updates the route when the switch is clicked", async () => {
        let route: VcnRoute = {
            id: "route-7",
            prefix: "10.20.0.0/16",
            nodeName: "subnet-router",
            advertised: true,
            enabled: false,
        }
        const listRoutes = vi.spyOn(VcnApi, "ListVcnRoutes")
            .mockImplementation(() => Promise.resolve({routes: [route]}))
        const setRouteEnabled = vi.spyOn(VcnApi, "SetVcnRouteEnabled").mockImplementation(({enabled}) => {
            route = {...route, enabled}
            return Promise.resolve({})
        })
        renderRoutes()

        const row = await screen.findByRole("row", {name: /10\.20\.0\.0\/16/})
        expect(listRoutes).toHaveBeenCalledWith({networkId: "network-1"}, expect.anything())
        expect(within(row).getByRole("cell", {name: "subnet-router"})).toBeInTheDocument()
        expect(within(row).getByRole("cell", {name: "Yes"})).toBeInTheDocument()

        const routeSwitch = within(row).getByRole("switch")
        expect(routeSwitch).not.toBeChecked()
        fireEvent.click(routeSwitch)

        await waitFor(() => {
            expect(setRouteEnabled).toHaveBeenCalledWith(
                {networkId: "network-1", routeId: "route-7", enabled: true},
                expect.anything(),
            )
            expect(routeSwitch).toBeChecked()
        })
    })

    it("reloads routes when Retry is clicked after a list failure", async () => {
        const listRoutes = vi.spyOn(VcnApi, "ListVcnRoutes")
            .mockRejectedValueOnce({code: 3, message: "Headscale rejected the route list"})
            .mockResolvedValueOnce({routes: []})
        renderRoutes()

        expect(await screen.findByText("Headscale rejected the route list")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Retry"}))

        expect(await screen.findByText("No routes are advertised on this network.")).toBeInTheDocument()
        expect(listRoutes).toHaveBeenCalledTimes(2)
    })
})
