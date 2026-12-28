import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {createMemoryRouter, RouterProvider} from "react-router-dom"
import {createElement} from "react"

import LoginPage from "@/pages/login/LoginPage.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"

const ping = vi.fn()

vi.mock("@/processes/api/velez.ts", () => ({
    velezService: {ping: () => ping()},
}))

function renderLogin() {
    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}})
    const router = createMemoryRouter([
        {path: "/login", element: createElement(LoginPage)},
        {path: "/", element: createElement("div", null, "DASHBOARD")},
    ], {initialEntries: ["/login"]})

    return render(createElement(QueryClientProvider, {client: queryClient}, createElement(RouterProvider, {router})))
}

describe("LoginPage", () => {
    beforeEach(() => {
        localStorage.clear()
        useToaster.setState({toasts: []})
    })

    afterEach(() => {
        vi.clearAllMocks()
    })

    it("shows inline and toast errors and stays on login when the connection fails", async () => {
        ping.mockRejectedValue(new TypeError("Failed to fetch"))

        renderLogin()
        fireEvent.click(screen.getByRole("button", {name: "Connect"}))

        await waitFor(() => expect(screen.getByRole("alert")).toBeInTheDocument())
        expect(screen.getByRole("alert").textContent).toContain("Cannot reach")
        expect(useToaster.getState().toasts).toHaveLength(1)
        expect(screen.queryByText("DASHBOARD")).not.toBeInTheDocument()
    })

    it("navigates to the dashboard when the ping succeeds", async () => {
        ping.mockResolvedValue({version: "1.2.3"})

        renderLogin()
        fireEvent.click(screen.getByRole("button", {name: "Connect"}))

        await waitFor(() => expect(screen.getByText("DASHBOARD")).toBeInTheDocument())
        expect(screen.queryByRole("alert")).not.toBeInTheDocument()
    })
})
