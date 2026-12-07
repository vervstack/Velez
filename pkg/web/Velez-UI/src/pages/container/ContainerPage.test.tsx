import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {MemoryRouter, Route, Routes} from "react-router-dom"

import {SmerdStatus} from "@/app/api/velez"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useGetContainerQuery, useStartContainerMutation, useStopContainerMutation, useRestartContainerMutation, useDropContainerMutation} from "@/processes/queries/containers.ts"
import ContainerPage from "@/pages/container/ContainerPage.tsx"

vi.mock("@/processes/queries/containers.ts", () => ({
    useGetContainerQuery: vi.fn(),
    useStartContainerMutation: vi.fn(),
    useStopContainerMutation: vi.fn(),
    useRestartContainerMutation: vi.fn(),
    useDropContainerMutation: vi.fn(),
}))

function renderPage(status: SmerdStatus, linkedServiceName?: string) {
    const start = vi.fn().mockResolvedValue(undefined)
    const stop = vi.fn().mockResolvedValue(undefined)
    const restart = vi.fn().mockResolvedValue(undefined)
    const drop = vi.fn().mockResolvedValue(undefined)
    vi.mocked(useGetContainerQuery).mockReturnValue({data: {id: "container-id", name: "container", status, linkedServiceName}} as ReturnType<typeof useGetContainerQuery>)
    vi.mocked(useStartContainerMutation).mockReturnValue({mutateAsync: start} as unknown as ReturnType<typeof useStartContainerMutation>)
    vi.mocked(useStopContainerMutation).mockReturnValue({mutateAsync: stop} as unknown as ReturnType<typeof useStopContainerMutation>)
    vi.mocked(useRestartContainerMutation).mockReturnValue({mutateAsync: restart} as unknown as ReturnType<typeof useRestartContainerMutation>)
    vi.mocked(useDropContainerMutation).mockReturnValue({mutateAsync: drop} as unknown as ReturnType<typeof useDropContainerMutation>)
    render(<MemoryRouter initialEntries={["/container/container-id"]}>
        <Routes><Route path="/container/:id" element={<ContainerPage/>}/><Route path="/" element={<div>Home page</div>}/><Route path="/service/:name" element={<div>Service page</div>}/></Routes>
        <Dialog/>
    </MemoryRouter>)
    return {start, stop, restart, drop}
}

afterEach(() => {
    useDialog.setState({children: null, IsClickOffClosesDialog: true})
    vi.clearAllMocks()
})

describe("ContainerPage lifecycle", () => {
    it("enables stop and restart for a running container", () => {
        renderPage(SmerdStatus.running)
        expect(screen.getByRole("button", {name: /Start/})).toBeDisabled()
        expect(screen.getByRole("button", {name: /Stop/})).toBeEnabled()
        expect(screen.getByRole("button", {name: /Restart/})).toBeEnabled()
        expect(screen.getByRole("button", {name: /Drop/})).toBeEnabled()
    })

    it("enables start for a stopped container", () => {
        renderPage(SmerdStatus.exited)
        expect(screen.getByRole("button", {name: /Start/})).toBeEnabled()
        expect(screen.getByRole("button", {name: /Stop/})).toBeDisabled()
        expect(screen.getByRole("button", {name: /Restart/})).toBeDisabled()
        expect(screen.getByRole("button", {name: /Drop/})).toBeEnabled()
    })

    it("stops the container only after confirmation", async () => {
        const {stop} = renderPage(SmerdStatus.running)
        fireEvent.click(screen.getByRole("button", {name: /Stop/}))
        expect(stop).not.toHaveBeenCalled()
        expect(screen.getByText("Stop container?")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Stop"}))
        await waitFor(() => expect(stop).toHaveBeenCalledWith("container-id"))
    })

    it("returns to the linked service after dropping a container", async () => {
        const {drop} = renderPage(SmerdStatus.exited, "api")
        fireEvent.click(screen.getByRole("button", {name: /Drop/}))
        expect(drop).not.toHaveBeenCalled()
        fireEvent.click(screen.getByRole("button", {name: "Drop"}))
        await waitFor(() => expect(drop).toHaveBeenCalledWith("container-id"))
        expect(await screen.findByText("Service page")).toBeInTheDocument()
    })
})
