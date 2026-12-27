import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"

import RegistryInstanceRow from "@/pages/container-registry/components/RegistryInstanceRow/RegistryInstanceRow.tsx"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import type {RegistryInstance} from "@/app/api/velez"

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({useDialog: vi.fn()}))

vi.mock("@/pages/container-registry/components/RegistryInstanceCredentials/RegistryInstanceCredentials.tsx", () => ({
    default: () => null,
}))

function renderRow(instance: Partial<RegistryInstance>) {
    const OpenDialog = vi.fn()
    vi.mocked(useDialog).mockReturnValue(
        {OpenDialog} as Partial<ReturnType<typeof useDialog>> as ReturnType<typeof useDialog>
    )

    const fullInstance: RegistryInstance = {
        name: "my-registry", environment: "prod", port: 5000, username: "verv",
        status: "running", uiPort: 0, ...instance,
    }

    render(
        <MemoryRouter>
            <RegistryInstanceRow instance={fullInstance}/>
        </MemoryRouter>
    )
    return {OpenDialog}
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("RegistryInstanceRow", () => {
    it("hides the image browser button when ui_port is 0", () => {
        renderRow({uiPort: 0})

        expect(screen.queryByText(/Open image browser/)).not.toBeInTheDocument()
    })

    it("shows and opens the image browser link when ui_port is set and the instance is running", () => {
        const openSpy = vi.spyOn(window, "open").mockImplementation(() => null)
        renderRow({uiPort: 8080, status: "running"})

        fireEvent.click(screen.getByText(/Open image browser/))

        expect(openSpy).toHaveBeenCalledWith(expect.stringContaining(":8080"), "_blank")
    })

    it("hides environment, port, credentials and drop actions", () => {
        renderRow({name: "my-registry"})

        expect(screen.queryByText("prod")).not.toBeInTheDocument()
        expect(screen.queryByText("5000")).not.toBeInTheDocument()
        expect(screen.queryByText("verv")).not.toBeInTheDocument()
        expect(screen.queryByRole("button", {name: "Credentials"})).not.toBeInTheDocument()
        expect(screen.queryByRole("button", {name: "Drop"})).not.toBeInTheDocument()
    })

    it("shows the display name and links by the instance name", () => {
        renderRow({name: "cr_main", displayName: "main"})

        expect(screen.getByRole("link", {name: "main"})).toHaveAttribute("href", expect.stringContaining("cr_main"))
    })

    it("falls back to the instance name when there is no display name", () => {
        renderRow({name: "my-registry", displayName: ""})

        expect(screen.getByRole("link", {name: "my-registry"})).toBeInTheDocument()
    })
})
