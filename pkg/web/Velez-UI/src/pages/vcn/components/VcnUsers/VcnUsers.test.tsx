import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {expect, it, vi} from "vitest"

import Dialog from "@/app/hooks/dialog/Dialog.tsx"
import VcnUsers from "@/pages/vcn/components/VcnUsers/VcnUsers.tsx"
import {useCreateVcnNetworkUserMutation, useDeleteVcnNetworkUserMutation, useRemoveVcnPeerMutation, useVcnNetworkUsersQuery} from "@/processes/queries/vcn.ts"

vi.mock("@/processes/queries/vcn.ts", () => ({
    useCreateVcnNetworkUserMutation: vi.fn(),
    useDeleteVcnNetworkUserMutation: vi.fn(),
    useRemoveVcnPeerMutation: vi.fn(),
    useVcnNetworkUsersQuery: vi.fn(),
}))

type UsersQuery = ReturnType<typeof useVcnNetworkUsersQuery>
type CreateUser = ReturnType<typeof useCreateVcnNetworkUserMutation>
type DeleteUser = ReturnType<typeof useDeleteVcnNetworkUserMutation>
type RemovePeer = ReturnType<typeof useRemoveVcnPeerMutation>

function renderUsers(query: Partial<UsersQuery>) {
    const mutate = vi.fn()
    const remove = vi.fn().mockResolvedValue({})
    vi.mocked(useCreateVcnNetworkUserMutation).mockReturnValue({mutate, reset: vi.fn()} as Partial<CreateUser> as CreateUser)
    vi.mocked(useDeleteVcnNetworkUserMutation).mockReturnValue({reset: vi.fn()} as Partial<DeleteUser> as DeleteUser)
    vi.mocked(useRemoveVcnPeerMutation).mockReturnValue({mutateAsync: remove, reset: vi.fn()} as Partial<RemovePeer> as RemovePeer)
    vi.mocked(useVcnNetworkUsersQuery).mockReturnValue(query as UsersQuery)
    render(<><VcnUsers networkId="network-1"/><Dialog/></>)
    return {mutate, remove}
}

it("places the title, search, and create action in the header", () => {
    renderUsers({isSuccess: true, data: [{id: "123", name: "existing-user", nodes: []}]})
    const header = screen.getByRole("heading", {name: "Users"}).closest("header")
    expect(header).toContainElement(screen.getByRole("searchbox", {name: "Search users"}))
    expect(header).toContainElement(screen.getByRole("button", {name: "Create user"}))
    expect(screen.getByRole("rowheader", {name: "existing-user"})).toBeInTheDocument()
})

it("filters by name or id without case sensitivity", async () => {
    renderUsers({isSuccess: true, data: [{id: "ABC", name: "Alice", nodes: []}, {id: "def", name: "Bob", nodes: []}]})
    const search = screen.getByRole("searchbox", {name: "Search users"})
    fireEvent.change(search, {target: {value: "ali"}})
    await waitFor(() => expect(screen.queryByRole("rowheader", {name: "Bob"})).not.toBeInTheDocument())
    fireEvent.change(search, {target: {value: "DEF"}})
    await waitFor(() => expect(screen.getByRole("rowheader", {name: "Bob"})).toBeInTheDocument())
    await waitFor(() => expect(screen.queryByRole("rowheader", {name: "Alice"})).not.toBeInTheDocument())
})

it("validates and creates a user in a dialog", () => {
    const {mutate} = renderUsers({isSuccess: true, data: []})
    fireEvent.click(screen.getByRole("button", {name: "Create user"}))
    const name = screen.getByRole("textbox", {name: "User name"})
    const create = screen.getByRole("button", {name: "Create"})
    fireEvent.click(create)
    expect(screen.getByText("Enter a user name.")).toBeInTheDocument()
    fireEvent.change(name, {target: {value: " new-user "}})
    fireEvent.click(create)
    expect(mutate).toHaveBeenCalledWith("new-user", expect.objectContaining({onSuccess: expect.any(Function)}))
    fireEvent.click(screen.getByRole("button", {name: "Cancel"}))
})

it("shows a node inline and unregisters it after confirmation", async () => {
    const {remove} = renderUsers({isSuccess: true, data: [{id: "123", name: "Alice", nodes: [
        {id: "node-1", host: "laptop", status: "online", ipAddresses: ["100.64.0.1"]},
    ]}]})
    expect(screen.getByText("100.64.0.1")).toBeInTheDocument()
    expect(screen.getByText("online")).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", {name: "Unregister laptop"}))
    fireEvent.click(screen.getByRole("button", {name: "Unregister"}))
    await waitFor(() => expect(remove).toHaveBeenCalledWith("node-1"))
})

it("shows three table skeleton rows while loading", () => {
    renderUsers({isLoading: true, isFetching: true})
    expect(screen.getAllByRole("row", {name: "Loading user"})).toHaveLength(3)
})

it("refetches users on retry", () => {
    const refetch = vi.fn()
    renderUsers({isError: true, refetch, error: new Error("Headscale is unavailable.")})
    fireEvent.click(screen.getByRole("button", {name: "Retry"}))
    expect(refetch).toHaveBeenCalledOnce()
})

it("shows three nodes inline and opens the complete node list", () => {
    renderUsers({isSuccess: true, data: [{id: "123", name: "Alice", nodes: [
        {id: "1", host: "first"}, {id: "2", host: "second"},
        {id: "3", host: "third"}, {id: "4", host: "fourth"},
    ]}]})
    expect(screen.getByText("first")).toBeInTheDocument()
    expect(screen.queryByText("fourth")).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", {name: "1 more nodes"}))
    expect(screen.getByText("fourth")).toBeInTheDocument()
    expect(screen.getAllByRole("button", {name: "Unregister first"})).toHaveLength(2)
})
