import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {afterEach, describe, expect, it, vi} from "vitest"

import {VcnApi, type Namespace} from "@/app/api/velez/verv_closed_network.pb"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import VcnNetworkDetails from "@/pages/vcn/components/VcnNetworkDetails/VcnNetworkDetails.tsx"

function renderDetails(source: "external" | "deployed", users: Namespace[] = []) {
    const network = {id: "network-1", name: "Office", source}
    const getNetwork = vi.spyOn(VcnApi, "GetNetwork")
        .mockResolvedValue({network, peers: [{id: "peer-2", host: "workstation"}]})
    const listUsers = vi.spyOn(VcnApi, "ListVcnNetworkUsers").mockResolvedValue({users})
    vi.spyOn(VcnApi, "ListVcnRoutes").mockResolvedValue({routes: []})
    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})

    render(
        <QueryClientProvider client={queryClient}>
            <VcnNetworkDetails networkId="network-1"/>
            <Dialog/>
        </QueryClientProvider>,
    )
    return {getNetwork, listUsers, network}
}

afterEach(() => {
    useDialog.getState().CloseDialog()
    vi.restoreAllMocks()
})

describe("VcnNetworkDetails", () => {
    it.each(["external", "deployed"] as const)("renders every management section for a %s network", async (source) => {
        renderDetails(source)

        expect(await screen.findByRole("heading", {name: "Office"})).toBeInTheDocument()
        expect(screen.getByRole("heading", {name: "Peers (1)"})).toBeInTheDocument()
        expect(screen.getByRole("heading", {name: "API keys"})).toBeInTheDocument()
        expect(screen.getByRole("heading", {name: "Users"})).toBeInTheDocument()
        expect(screen.getByRole("heading", {name: "Routes"})).toBeInTheDocument()
        expect(screen.getByRole("heading", {name: "Preauth keys"})).toBeInTheDocument()
    })

    it("removes the selected peer after confirmation and refreshes the network", async () => {
        const {getNetwork, network} = renderDetails("external")
        const removePeer = vi.spyOn(VcnApi, "RemoveVcnPeer").mockImplementation(() => {
            getNetwork.mockResolvedValue({network, peers: []})
            return Promise.resolve({})
        })

        fireEvent.click(await screen.findByRole("button", {name: "Remove peer workstation"}))
        expect(removePeer).not.toHaveBeenCalled()
        fireEvent.click(screen.getByRole("button", {name: "Remove peer"}))

        expect(await screen.findByRole("heading", {name: "Peers (0)"})).toBeInTheDocument()
        await waitFor(() => expect(removePeer).toHaveBeenCalledWith(
            {networkId: "network-1", peerId: "peer-2"},
            expect.anything(),
        ))
    })

    it("clears the preauth selection after deleting a user from the network", async () => {
        const {getNetwork, listUsers, network} = renderDetails("external", [{id: "7", name: "Alice"}])
        vi.spyOn(VcnApi, "ListVcnPreauthKeys").mockResolvedValue({keys: []})
        const deleteUser = vi.spyOn(VcnApi, "DeleteVcnNetworkUser").mockImplementation(() => {
            listUsers.mockResolvedValue({users: []})
            getNetwork.mockResolvedValue({network, peers: []})
            return Promise.resolve({})
        })

        const preauthKeys = within(await screen.findByRole("region", {name: "Preauth keys"}))
        fireEvent.click(await preauthKeys.findByRole("button", {name: "Select a user"}))
        fireEvent.mouseDown(await screen.findByText("Alice", {ignore: "th"}))
        expect(preauthKeys.getByRole("button", {name: "Create key"})).toBeInTheDocument()
        expect(listUsers).toHaveBeenCalledOnce()
        expect(listUsers).toHaveBeenCalledWith({networkId: "network-1"}, expect.anything())

        fireEvent.click(screen.getByRole("button", {name: "Delete user Alice"}))
        fireEvent.click(screen.getByRole("button", {name: "Delete user"}))

        expect(await preauthKeys.findByText("Create a user to manage preauth keys.")).toBeInTheDocument()
        expect(preauthKeys.queryByRole("button", {name: "Create key"})).not.toBeInTheDocument()
        await waitFor(() => expect(screen.queryByRole("rowheader", {name: "Alice"})).not.toBeInTheDocument())
        expect(await screen.findByRole("heading", {name: "Peers (0)"})).toBeInTheDocument()
        expect(deleteUser).toHaveBeenCalledWith({networkId: "network-1", userId: "7"}, expect.anything())
    })

    it("shows a removal failure in Peers and reloads the network on Retry", async () => {
        const {getNetwork} = renderDetails("deployed")
        vi.spyOn(VcnApi, "RemoveVcnPeer")
            .mockRejectedValue({code: 3, message: "Headscale rejected the peer removal"})
        fireEvent.click(await screen.findByRole("button", {name: "Remove peer workstation"}))
        fireEvent.click(screen.getByRole("button", {name: "Remove peer"}))

        const peers = within(screen.getByRole("region", {name: "Peers"}))
        expect(await peers.findByText("Headscale rejected the peer removal")).toBeInTheDocument()
        fireEvent.click(peers.getByRole("button", {name: "Retry"}))

        await waitFor(() => expect(getNetwork).toHaveBeenCalledTimes(2))
        expect(peers.getByRole("rowheader", {name: "workstation"})).toBeInTheDocument()
    })
})
