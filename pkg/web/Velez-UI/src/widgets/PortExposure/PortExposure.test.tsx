import {readFileSync} from "node:fs"
import {render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"

function renderPortExposure(isExposed: boolean, value: string) {
    return <PortExposure isExposed={isExposed} value={value} onExposureChange={vi.fn()} onValueChange={vi.fn()}/>
}

describe("PortExposure", () => {
    it("keeps the input mounted for collapse while removing it from the accessibility tree", () => {
        const {rerender} = render(renderPortExposure(false, "5432"))
        expect(screen.queryByRole("textbox", {name: "Port"})).not.toBeInTheDocument()

        rerender(renderPortExposure(true, "5432"))

        const input = screen.getByRole("textbox", {name: "Port"})
        expect(input).toBeEnabled()
        expect(input).toHaveValue("5432")

        rerender(renderPortExposure(false, "5432"))

        expect(screen.queryByRole("textbox", {name: "Port"})).not.toBeInTheDocument()
        expect(input).toBeInTheDocument()
        expect(input).toBeDisabled()
    })

    it("delays visibility on collapse and removes the transitions for reduced motion", () => {
        const stylesheet = readFileSync("src/widgets/PortExposure/PortExposure.module.css", "utf8")

        expect(stylesheet).toMatch(/grid-template-rows: 0fr;[^}]*visibility 0s linear 0\.25s;/)
        expect(stylesheet).toMatch(/grid-template-rows: 1fr;[^}]*visibility 0s;/)
        expect(stylesheet).toMatch(/prefers-reduced-motion: reduce\)\s*\{[^}]*transition: none;/)
    })

    it.each(["", "  "])("shows automatic assignment for %j", (value) => {
        render(renderPortExposure(true, value))

        const input = screen.getByRole("textbox", {name: "Port"})
        expect(input).toHaveAccessibleDescription("Automatically assigned")
        expect(input).toBeValid()
    })

    it.each(["1", "65535"])("accepts boundary port %s", (value) => {
        render(renderPortExposure(true, value))

        expect(screen.getByRole("textbox", {name: "Port"})).toBeValid()
        expect(screen.queryByText("Automatically assigned")).not.toBeInTheDocument()
    })

    it.each(["0", "-1", "1.5", "1e2", "65536"])("shows the inline error for %s", (value) => {
        render(renderPortExposure(true, value))

        expect(screen.getByRole("textbox", {name: "Port"})).toBeInvalid()
        expect(screen.getByText("Enter a whole port from 1 to 65535")).toBeInTheDocument()
    })

    it("locks both controls when disabled", () => {
        render(<PortExposure isExposed value="15432" disabled onExposureChange={vi.fn()} onValueChange={vi.fn()}/>)

        expect(screen.getByRole("checkbox", {name: "Expose port"})).toBeDisabled()
        expect(screen.getByRole("textbox", {name: "Port"})).toBeDisabled()
    })
})
