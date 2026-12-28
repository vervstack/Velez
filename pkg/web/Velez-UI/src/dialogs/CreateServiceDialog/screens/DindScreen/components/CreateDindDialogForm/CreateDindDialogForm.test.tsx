import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"

import {dindsService} from "@/processes/api/dinds.ts"
import {useSysboxStatusQuery} from "@/processes/queries/settings.ts"
import CreateDindDialogForm
    from "@/dialogs/CreateServiceDialog/screens/DindScreen/components/CreateDindDialogForm/CreateDindDialogForm.tsx"

vi.mock("@/processes/api/dinds.ts", () => ({
    dindsService: {checkDindPorts: vi.fn().mockResolvedValue({})},
}))
vi.mock("@/processes/queries/settings.ts", () => ({useSysboxStatusQuery: vi.fn()}))

function inputFor(label: string) {
    return screen.getByText(label).previousElementSibling as HTMLInputElement
}

function renderForm(isSysboxRegistered = true) {
    const onSubmit = vi.fn()
    const onCancel = vi.fn()

    vi.mocked(useSysboxStatusQuery).mockReturnValue(
        {data: {isRuntimeRegistered: isSysboxRegistered}, isLoading: false} as ReturnType<typeof useSysboxStatusQuery>,
    )
    render(<CreateDindDialogForm onSubmit={onSubmit} onCancel={onCancel}/>)
    return {onSubmit, onCancel}
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("CreateDindDialogForm", () => {
    it("disables Create while the name is blank", () => {
        renderForm()

        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()

        fireEvent.change(inputFor("Name"), {target: {value: "   "}})
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
    })

    it("shows the name error and disables Create when the name is invalid", () => {
        renderForm()

        fireEvent.change(inputFor("Name"), {target: {value: "Bad Name"}})

        expect(screen.getByRole("alert")).toHaveTextContent("Instance name must be 2-32 characters")
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
    })

    it("submits the trimmed name with Sysbox enabled when Create is clicked", async () => {
        const {onSubmit} = renderForm()
        fireEvent.change(inputFor("Name"), {target: {value: " ci "}})

        fireEvent.click(screen.getByRole("button", {name: "Create"}))

        await waitFor(() => expect(onSubmit).toHaveBeenCalledWith(
            {name: "ci", environment: undefined, isSysboxEnabled: true},
        ))
    })

    it("submits Sysbox disabled after the user turns the toggle off", async () => {
        const {onSubmit} = renderForm()
        fireEvent.change(inputFor("Name"), {target: {value: "ci"}})
        fireEvent.click(screen.getByRole("checkbox", {name: "Sysbox isolation"}))

        fireEvent.click(screen.getByRole("button", {name: "Create"}))

        await waitFor(() => expect(onSubmit.mock.calls[0][0].isSysboxEnabled).toBe(false))
    })

    it("blocks submission when ports are occupied", async () => {
        vi.mocked(dindsService.checkDindPorts).mockResolvedValueOnce({occupiedPorts: [8080]})
        const {onSubmit} = renderForm()
        fireEvent.change(inputFor("Name"), {target: {value: "ci"}})
        fireEvent.click(screen.getByRole("button", {name: "Create"}))
        expect(await screen.findByRole("alert")).toHaveTextContent("Ports unavailable on host: 8080")
        expect(onSubmit).not.toHaveBeenCalled()
    })

    it("keeps Sysbox unchecked and disabled when sysbox-runc is not registered", () => {
        renderForm(false)
        const checkbox = screen.getByRole("checkbox", {name: "Sysbox isolation"})
        expect(checkbox).toBeDisabled()
        expect(checkbox).not.toBeChecked()
    })

    it("allows Create with mTLS socket exposed and no port to auto-assign a free port", async () => {
        const {onSubmit} = renderForm()
        fireEvent.change(inputFor("Name"), {target: {value: "ci"}})
        fireEvent.click(screen.getByRole("checkbox", {name: "Expose Docker socket with mTLS"}))

        const create = screen.getByRole("button", {name: "Create"})
        await waitFor(() => expect(create).toBeEnabled())
        fireEvent.click(create)

        await waitFor(() => expect(onSubmit).toHaveBeenCalled())
        expect(vi.mocked(dindsService.checkDindPorts).mock.calls[0][0].socketHostPort).toBeUndefined()
        expect(onSubmit.mock.calls[0][0].exposeSocket).toBe(true)
        expect(onSubmit.mock.calls[0][0].socketHostPort).toBeUndefined()
    })

    it("calls onCancel when Cancel is clicked", () => {
        const {onCancel} = renderForm()

        fireEvent.click(screen.getByRole("button", {name: "Cancel"}))

        expect(onCancel).toHaveBeenCalledTimes(1)
    })
})
