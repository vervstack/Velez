import {fireEvent, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import {Port} from "@/model/smerds/Smerds.ts"
import {renderWithPortQueries} from "@/testing/renderWithPortQueries.tsx"
import PortsWidget from "@/widgets/PortsWidget.tsx"

describe("PortsWidget", () => {
    it("never mutates incoming ports array or entry objects on add, edit, or delete", () => {
        const first: Port = {servicePort: 80, exposedPort: 8080}
        const second: Port = {servicePort: 443, exposedPort: 8443}
        const initialPorts: Port[] = [first, second]
        const snapshot = structuredClone(initialPorts)
        const onChange = vi.fn()

        const {container, rerender} = renderWithPortQueries(
            <PortsWidget ports={initialPorts} onChange={onChange}/>,
        )

        const inputs = screen.getAllByRole("textbox")
        fireEvent.change(inputs[0], {target: {value: "3000"}})
        fireEvent.change(inputs[1], {target: {value: "9000"}})

        const actionButtons = container.querySelectorAll("[class*=\"AddButton\"]")
        fireEvent.click(actionButtons[0])
        fireEvent.click(actionButtons[1])

        expect(initialPorts).toEqual(snapshot)
        expect(initialPorts[0]).toBe(first)
        expect(initialPorts[1]).toBe(second)
        expect(onChange).toHaveBeenCalled()

        for (const [nextPorts] of onChange.mock.calls) {
            expect(nextPorts).not.toBe(initialPorts)
        }

        rerender(<PortsWidget ports={initialPorts} onChange={onChange}/>)
        expect(initialPorts).toEqual(snapshot)
    })
})
