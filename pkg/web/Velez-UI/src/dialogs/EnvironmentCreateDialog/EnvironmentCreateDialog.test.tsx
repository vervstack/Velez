import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import EnvironmentCreateDialog from "@/dialogs/EnvironmentCreateDialog/EnvironmentCreateDialog.tsx"
import {CreateEnvironmentMutation} from "@/processes/queries/control_plane.ts"

vi.mock("@/processes/queries/control_plane.ts", () => ({CreateEnvironmentMutation: vi.fn()}))

describe("EnvironmentCreateDialog", () => {
    it("shows a required error after the empty name field loses focus", () => {
        const mutate = vi.fn()
        type Mutation = ReturnType<typeof CreateEnvironmentMutation>
        vi.mocked(CreateEnvironmentMutation).mockReturnValue({mutate, isPending: false} as Partial<Mutation> as Mutation)
        render(<EnvironmentCreateDialog onCancel={vi.fn()} onCreated={vi.fn()}/>)

        const input = screen.getByText("Name").previousElementSibling as HTMLInputElement
        fireEvent.focus(input)
        fireEvent.blur(input)
        expect(screen.getByRole("alert")).toHaveTextContent("Name is required.")
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
        expect(mutate).not.toHaveBeenCalled()

        fireEvent.change(input, {target: {value: "staging"}})
        expect(screen.queryByRole("alert")).not.toBeInTheDocument()
        expect(screen.getByRole("button", {name: "Create"})).toBeEnabled()
    })
})
