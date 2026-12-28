import {fireEvent, screen, waitFor} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PortPairInput from "@/components/complex/PortMappingsEditor/PortPairInput.tsx"
import {renderWithPortQueries} from "@/testing/renderWithPortQueries.tsx"

describe("PortPairInput", () => {
    it("renders both service and host inputs when onServicePortChange is provided", () => {
        const onServicePortChange = vi.fn()
        const onHostPortChange = vi.fn()
        renderWithPortQueries(
            <PortPairInput
                servicePort={80}
                onServicePortChange={onServicePortChange}
                hostPort={8080}
                onHostPortChange={onHostPortChange}
            />,
        )

        const inputs = screen.getAllByRole("textbox")
        expect(inputs).toHaveLength(2)
        fireEvent.change(inputs[0], {target: {value: "3000"}})
        expect(onServicePortChange).toHaveBeenCalledWith(3000)
    })

    it("renders host-only input and reports invalid port", async () => {
        const onValidityChange = vi.fn()
        renderWithPortQueries(
            <PortPairInput
                hostPort={0}
                onHostPortChange={vi.fn()}
                onValidityChange={onValidityChange}
            />,
        )

        expect(screen.getAllByRole("textbox")).toHaveLength(1)
        expect(screen.getByText("Port 0 is outside this node's allowed pool")).toBeInTheDocument()
        await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(false))
    })
})
