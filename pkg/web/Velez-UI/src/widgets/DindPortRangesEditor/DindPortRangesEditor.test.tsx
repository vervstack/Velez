import {useState} from "react"
import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import DindPortRangesEditor from "@/widgets/DindPortRangesEditor/DindPortRangesEditor.tsx"
import type {PortRow} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"

function Editor() {
    const [rows, setRows] = useState<PortRow[]>([])
    return <DindPortRangesEditor rows={rows} onChange={setRows}/>
}

describe("DindPortRangesEditor", () => {
    it("adds, converts and removes a port", () => {
        render(<Editor/>)
        expect(screen.getByText("No ports exposed on host by default.")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Add port / range"}))
        expect(screen.queryByRole("button", {name: "Make a range"})).not.toBeInTheDocument()
        fireEvent.change(screen.getByLabelText("Port"), {target: {value: "80"}})
        fireEvent.click(screen.getByRole("button", {name: "Make a range"}))
        expect(screen.getByLabelText("Port range from")).toHaveValue("80")
        expect(screen.getByLabelText("Port range to")).toHaveValue("80")
        expect(screen.getByText("-")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Remove port range"}))
        expect(screen.getByText("No ports exposed on host by default.")).toBeInTheDocument()
    })
})
