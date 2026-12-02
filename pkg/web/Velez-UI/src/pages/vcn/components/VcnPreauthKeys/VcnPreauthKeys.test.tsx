import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {ServiceError} from "@vervstack/chures"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import {VcnApi, type VcnPreauthKey} from "@/app/api/velez/verv_closed_network.pb.ts"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import VcnPreauthKeys from "@/pages/vcn/components/VcnPreauthKeys/VcnPreauthKeys.tsx"

function renderPreauthKeys() {
    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})

    return render(
        <QueryClientProvider client={queryClient}>
            <VcnPreauthKeys networkId="network-1"/>
            <Dialog/>
        </QueryClientProvider>,
    )
}

async function selectUser(name: string, previousSelection = "Select a user") {
    fireEvent.click(await screen.findByRole("button", {name: previousSelection}))
    fireEvent.mouseDown(await screen.findByText(name))
}

beforeEach(() => {
    vi.spyOn(VcnApi, "ListVcnNetworkUsers").mockResolvedValue({
        users: [{id: "7", name: "Alice"}, {id: "8", name: "Bob"}],
    })
})

afterEach(() => {
    useDialog.getState().CloseDialog()
    vi.restoreAllMocks()
})

describe("VcnPreauthKeys", () => {
    it("lists masked keys and reveals a newly created key until Close is clicked", async () => {
        const newlyCreatedSecret = "newly-created-secret"
        const unexpectedListSecret = "unexpected-list-secret"
        const keys: VcnPreauthKey[] = [{id: "5", key: unexpectedListSecret}]
        const listKeys = vi.spyOn(VcnApi, "ListVcnPreauthKeys")
            .mockImplementation(() => Promise.resolve({keys: [...keys]}))
        const createKey = vi.spyOn(VcnApi, "CreateVcnPreauthKey")
            .mockImplementation(({reusable, ephemeral}) => {
                keys.push({id: "6", key: "headscale-***", reusable, ephemeral})
                return Promise.resolve({key: {id: "6", key: newlyCreatedSecret}})
            })

        renderPreauthKeys()
        expect(listKeys).not.toHaveBeenCalled()
        await selectUser("Alice")

        const table = await screen.findByRole("table", {name: "Headscale preauth keys"})
        expect(within(table).getByRole("rowheader", {name: "5"})).toBeInTheDocument()
        expect(within(table).getByRole("cell", {name: "***"})).toBeInTheDocument()
        expect(screen.queryByText(unexpectedListSecret)).not.toBeInTheDocument()
        expect(VcnApi.ListVcnNetworkUsers).toHaveBeenCalledWith({networkId: "network-1"}, expect.anything())
        expect(listKeys).toHaveBeenCalledWith({networkId: "network-1", namespaceId: "7"}, expect.anything())

        fireEvent.click(screen.getByRole("checkbox", {name: "Reusable"}))
        fireEvent.click(screen.getByRole("button", {name: "Create key"}))

        expect(await screen.findByText(newlyCreatedSecret)).toBeInTheDocument()
        expect(createKey).toHaveBeenCalledWith(
            {networkId: "network-1", namespaceId: "7", reusable: true, ephemeral: false},
            expect.anything(),
        )
        expect(createKey.mock.calls[0][0]).not.toHaveProperty("expirationSeconds")
        expect(await screen.findByRole("cell", {name: "headscale-***"})).toBeInTheDocument()
        expect(listKeys).toHaveBeenCalledTimes(2)

        fireEvent.click(screen.getByRole("button", {name: "Close"}))
        await waitFor(() => expect(screen.queryByText(newlyCreatedSecret)).not.toBeInTheDocument())
        expect(screen.getByRole("cell", {name: "headscale-***"})).toBeInTheDocument()
    })

    it("validates the expiration, sends valid seconds, and discards the secret when switching users", async () => {
        const createdKey = "one-time-secret"
        vi.spyOn(VcnApi, "ListVcnPreauthKeys").mockResolvedValue({keys: []})
        const createKey = vi.spyOn(VcnApi, "CreateVcnPreauthKey").mockResolvedValue({key: {key: createdKey}})

        renderPreauthKeys()
        await selectUser("Alice")

        const expiration = screen.getByRole("textbox", {name: "Expires in (seconds)"})
        const createButton = screen.getByRole("button", {name: "Create key"})
        fireEvent.change(expiration, {target: {value: "4294967296"}})
        fireEvent.click(createButton)

        expect(await screen.findByText("Enter a whole number from 1 to 4,294,967,295.")).toBeInTheDocument()
        expect(createKey).not.toHaveBeenCalled()

        fireEvent.change(expiration, {target: {value: "3600"}})
        fireEvent.click(createButton)
        expect(await screen.findByText(createdKey)).toBeInTheDocument()
        expect(createKey).toHaveBeenCalledWith(
            {networkId: "network-1", namespaceId: "7", reusable: false, ephemeral: false, expirationSeconds: 3600},
            expect.anything(),
        )

        await selectUser("Bob", "Alice")
        expect(screen.getByRole("button", {name: "Bob"})).toBeInTheDocument()
        expect(screen.queryByText(createdKey)).not.toBeInTheDocument()
    })

    it("retries the list request for the selected user when Retry is clicked", async () => {
        const listKeys = vi.spyOn(VcnApi, "ListVcnPreauthKeys")
            .mockRejectedValueOnce(new ServiceError({title: "Headscale user could not be loaded"}))
            .mockResolvedValueOnce({keys: []})

        renderPreauthKeys()
        await selectUser("Alice")

        expect(await screen.findByText("Headscale user could not be loaded")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Retry"}))

        expect(await screen.findByText("No preauth keys for this user.")).toBeInTheDocument()
        expect(listKeys).toHaveBeenCalledTimes(2)
    })
})

describe("Expiring VCN preauth keys", () => {
    it("requires the original key and confirmation before requesting expiry", async () => {
        const listKeys = vi.spyOn(VcnApi, "ListVcnPreauthKeys")
            .mockResolvedValue({keys: [{id: "5", key: "headscale-***"}]})
        const expireKey = vi.spyOn(VcnApi, "ExpireVcnPreauthKey")
            .mockRejectedValueOnce(new ServiceError({title: "Could not expire original-secret"}))
            .mockResolvedValueOnce({})

        renderPreauthKeys()
        await selectUser("Alice")
        expect(await screen.findByRole("cell", {name: "headscale-***"})).toBeInTheDocument()
        expect(screen.getByText("To expire a key, enter the full secret shown when it was created."))
            .toBeInTheDocument()

        const secret = screen.getByLabelText("Original preauth key")
        const expireButton = screen.getByRole("button", {name: "Expire key"})
        fireEvent.change(secret, {target: {value: "headscale-***"}})
        fireEvent.click(expireButton)
        expect(screen.getByText("Enter the full preauth key.")).toBeInTheDocument()
        expect(expireKey).not.toHaveBeenCalled()

        fireEvent.change(secret, {target: {value: "original-secret"}})
        fireEvent.click(expireButton)
        const confirmButton = screen.getByRole("button", {name: "Expire preauth key"})
        expect(expireKey).not.toHaveBeenCalled()
        fireEvent.click(confirmButton)

        expect(await screen.findByText("Could not expire [redacted]")).toBeInTheDocument()
        expect(screen.queryByText("Could not expire original-secret")).not.toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Retry"}))
        await waitFor(() => expect(listKeys).toHaveBeenCalledTimes(2))

        fireEvent.click(expireButton)
        fireEvent.click(screen.getByRole("button", {name: "Expire preauth key"}))

        await waitFor(() => {
            expect(expireKey).toHaveBeenCalledWith(
                {networkId: "network-1", namespaceId: "7", key: "original-secret"},
                expect.anything(),
            )
            expect(expireKey).toHaveBeenCalledTimes(2)
            expect(secret).toHaveValue("")
            expect(listKeys).toHaveBeenCalledTimes(3)
        })
    })
})
