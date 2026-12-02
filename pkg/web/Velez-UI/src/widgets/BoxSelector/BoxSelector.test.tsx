import {describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, within} from "@testing-library/react"

import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"

describe("BoxSelector", () => {
    it("selects small by default", () => {
        render(<BoxSelector onChange={vi.fn()}/>)

        const options = within(screen.getByRole("group", {name: "Box"}))
        expect(options.getAllByRole("button")).toHaveLength(3)
        expect(options.getByRole("button", {pressed: true})).toHaveAccessibleName("small")
    })

    it.each(["medium", "large"])("selects %s when its option is clicked", (box) => {
        const onChange = vi.fn()
        const {rerender} = render(<BoxSelector value="small" onChange={onChange}/>)
        fireEvent.click(screen.getByRole("button", {name: box, pressed: false}))
        expect(onChange).toHaveBeenCalledWith(box)

        rerender(<BoxSelector value={box} onChange={onChange}/>)
        expect(screen.getByRole("button", {pressed: true})).toHaveAccessibleName(box)
    })

    it("selects small when the form supplies an unknown box", () => {
        render(<BoxSelector value="unknown" onChange={vi.fn()}/>)

        expect(screen.getByRole("button", {pressed: true})).toHaveAccessibleName("small")
    })
})
