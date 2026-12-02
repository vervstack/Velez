import {fireEvent, render, screen} from "@testing-library/react"
import {expect, it, vi} from "vitest"

import VcnUsers from "@/pages/vcn/components/VcnUsers/VcnUsers.tsx"
import {
    useCreateVcnNetworkUserMutation,
    useDeleteVcnNetworkUserMutation,
    useVcnNetworkUsersQuery,
} from "@/processes/queries/vcn.ts"

vi.mock("@/processes/queries/vcn.ts", () => ({
    useCreateVcnNetworkUserMutation: vi.fn(),
    useDeleteVcnNetworkUserMutation: vi.fn(),
    useVcnNetworkUsersQuery: vi.fn(),
}))

type UsersQuery = ReturnType<typeof useVcnNetworkUsersQuery>
type CreateUser = ReturnType<typeof useCreateVcnNetworkUserMutation>
type DeleteUser = ReturnType<typeof useDeleteVcnNetworkUserMutation>

function renderUsers(query: Partial<UsersQuery>) {
    const mutate = vi.fn()
    vi.mocked(useCreateVcnNetworkUserMutation).mockReturnValue(
        {mutate, reset: vi.fn()} as Partial<CreateUser> as CreateUser,
    )
    vi.mocked(useDeleteVcnNetworkUserMutation).mockReturnValue({reset: vi.fn()} as Partial<DeleteUser> as DeleteUser)
    vi.mocked(useVcnNetworkUsersQuery).mockReturnValue(query as UsersQuery)

    render(<VcnUsers networkId="network-1"/>)
    return {mutate}
}

it("renders users for the active network", () => {
    renderUsers({isSuccess: true, data: [{id: "123", name: "existing-user"}]})

    expect(useVcnNetworkUsersQuery).toHaveBeenCalledWith("network-1")
    expect(useDeleteVcnNetworkUserMutation).toHaveBeenCalledWith("network-1")
    expect(screen.getByRole("cell", {name: "123"})).toBeInTheDocument()
    expect(screen.getByRole("rowheader", {name: "existing-user"})).toBeInTheDocument()
})

it("validates the name before creating a user and submits the trimmed name when valid", () => {
    const {mutate} = renderUsers({isSuccess: true, data: []})
    const name = screen.getByRole("textbox", {name: "User name"})
    const create = screen.getByRole("button", {name: "Create user"})

    fireEvent.click(create)
    expect(screen.getByText("Enter a user name.")).toBeInTheDocument()
    fireEvent.change(name, {target: {value: "   "}})
    fireEvent.click(create)
    expect(screen.getByText("Enter a user name.")).toBeInTheDocument()
    expect(mutate).not.toHaveBeenCalled()

    fireEvent.change(name, {target: {value: " new-user "}})
    fireEvent.click(create)
    expect(screen.queryByText("Enter a user name.")).not.toBeInTheDocument()
    expect(useCreateVcnNetworkUserMutation).toHaveBeenCalledWith("network-1")
    expect(mutate).toHaveBeenCalledOnce()
    expect(mutate).toHaveBeenCalledWith("new-user", expect.objectContaining({onSuccess: expect.any(Function)}))
})

it("refetches users when Retry is clicked after a list failure", () => {
    const refetch = vi.fn()
    const error = new Error("Headscale is unavailable.")
    renderUsers({isError: true, refetch, error})

    expect(screen.getByText(error.message)).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", {name: "Retry"}))
    expect(refetch).toHaveBeenCalledOnce()
})
