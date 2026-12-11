import {fireEvent, screen, within} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import {renderWithPortQueries as render} from "@/testing/renderWithPortQueries.tsx"
import InstanceScreen from "@/dialogs/CreateHaproxyInstanceDialog/InstanceScreen/InstanceScreen.tsx"
import {
    type HaproxyWizardContext,
    initialContext,
} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"

function screenProps(
    updateContext: (partial: Partial<HaproxyWizardContext>) => void,
    patch: Partial<HaproxyWizardContext> = {},
) {
    return {...initialContext, name: "proxy", ...patch, updateContext}
}

describe("HAProxy InstanceScreen", () => {
    it("uses the shared built-in box selector", () => {
        const updateContext = vi.fn()
        render(<InstanceScreen {...screenProps(updateContext)}/>)

        const group = within(screen.getByRole("group", {name: "Box"}))
        expect(group.getAllByRole("button")).toHaveLength(3)
        expect(group.getByRole("button", {pressed: true})).toHaveAccessibleName("small")

        fireEvent.click(group.getByRole("button", {name: "large"}))
        expect(updateContext).toHaveBeenCalledWith({box: "large"})
    })

    it("uses shared exposure controls without preselecting a port", () => {
        const updateContext = vi.fn()
        const {rerender} = render(<InstanceScreen {...screenProps(updateContext)}/>)

        fireEvent.click(screen.getByRole("checkbox", {name: "Expose port"}))
        expect(updateContext).toHaveBeenCalledWith({isPortExposed: true})

        rerender(<InstanceScreen {...screenProps(updateContext, {isPortExposed: true})}/>)

        expect(screen.getByRole("textbox", {name: "Port"})).toHaveValue("")
        expect(screen.getByText("Automatically assigned")).toBeInTheDocument()
        expect(screen.queryByText("5432")).not.toBeInTheDocument()
    })

    it("shows common inline validation", () => {
        const updateContext = vi.fn()
        render(<InstanceScreen {...screenProps(updateContext, {isPortExposed: true, port: "0"})}/>)

        expect(screen.getByRole("textbox", {name: "Port"})).toBeInvalid()
        expect(screen.getByText("Port 0 is outside this node's allowed pool")).toBeInTheDocument()
    })
})
