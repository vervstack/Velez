import {createElement, type ReactNode} from "react"
import {describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"

import {AuthRpcKind} from "@/processes/api/auth.ts"
import IssueTokenDialog from "@/pages/auth/IssueTokenDialog.tsx"
import {authService} from "@/processes/api/auth.ts"

const closeDialog = vi.fn()

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({CloseDialog: closeDialog, OpenDialog: vi.fn()}),
}))

vi.mock("@/processes/api/auth.ts", async (importOriginal) => ({
    ...await importOriginal<typeof import("@/processes/api/auth.ts")>(),
    authService: {
        getCatalog: vi.fn(async () => ({
            groups: [{
                name: "VelezAPI",
                fullName: "velez_api.VelezAPI",
                methods: [
                    {name: "ListSmerds", fullMethod: "/velez_api.VelezAPI/ListSmerds", kind: AuthRpcKind.AUTH_RPC_KIND_READ_ONLY},
                    {name: "CreateSmerd", fullMethod: "/velez_api.VelezAPI/CreateSmerd", kind: AuthRpcKind.AUTH_RPC_KIND_READ_WRITE},
                    {name: "DropSmerd", fullMethod: "/velez_api.VelezAPI/DropSmerd", kind: AuthRpcKind.AUTH_RPC_KIND_DELETE},
                ],
            }],
        })),
        listTokens: vi.fn(async () => ({tokens: []})),
        issueToken: vi.fn(async () => ({
            token: "vlt_plain_once",
            info: {id: "id1", name: "agent", tokenPrefix: "vlt_plain"},
        })),
        revokeToken: vi.fn(async () => ({})),
    },
}))

function renderWithClient(node: ReactNode) {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    return render(createElement(QueryClientProvider, {client}, node))
}

describe("IssueTokenDialog", () => {
    it("supports readonly filter + bulk select and shows plaintext once", async () => {
        renderWithClient(createElement(IssueTokenDialog))

        await screen.findByText("ListSmerds")
        fireEvent.click(screen.getByRole("radio", {name: "Read-only"}))
        await waitFor(() => {
            expect(screen.queryByText("CreateSmerd")).toBeNull()
            expect(screen.queryByText("DropSmerd")).toBeNull()
        })
        expect(screen.getByText("ListSmerds")).toBeInTheDocument()

        fireEvent.click(screen.getByRole("button", {name: /Select matching/}))
        expect(screen.getByText("1 RPCs selected")).toBeInTheDocument()

        fireEvent.change(screen.getByPlaceholderText("e.g. verv-prod-laptop"), {target: {value: "agent"}})
        fireEvent.click(screen.getByRole("button", {name: "Issue token"}))

        await waitFor(() => expect(screen.getByTestId("issued-token-value")).toHaveTextContent("vlt_plain_once"))
        expect(authService.issueToken).toHaveBeenCalledWith({
            name: "agent",
            allowedMethods: ["/velez_api.VelezAPI/ListSmerds"],
        })
    })
})
