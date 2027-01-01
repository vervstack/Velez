import {useState} from "react"
import {fireEvent, render, screen, within} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import StringListTable from "@/dialogs/PluginManageDialog/plugins/grafana/components/StringListTable.tsx"

function Harness({initial}: {initial: string[]}) {
    const [items, setItems] = useState(initial)
    return (
        <>
            <output data-testid="items-json">{JSON.stringify(items)}</output>
            <StringListTable title="Deny" items={items} onChange={setItems} addLabel="Add to Deny"/>
        </>
    )
}

function currentItems(): string[] {
    return JSON.parse(screen.getByTestId("items-json").textContent ?? "[]") as string[]
}

describe("StringListTable", () => {
    it("adds a validated item via + dialog and strips leading slash", () => {
        render(<Harness initial={["existing_svc"]}/>)
        fireEvent.click(screen.getByLabelText("Add to Deny"))

        const input = screen.getByPlaceholderText("Service name (VERV_SERVICE) or container name")
        fireEvent.change(input, {target: {value: "/new_service"}})
        fireEvent.click(screen.getByRole("button", {name: "Add"}))

        expect(currentItems()).toEqual(["existing_svc", "new_service"])
        expect(screen.queryByPlaceholderText("Service name (VERV_SERVICE) or container name")).toBeNull()
    })

    it("rejects duplicates and names with spaces inline", () => {
        render(<Harness initial={["svc_one"]}/>)
        fireEvent.click(screen.getByLabelText("Add to Deny"))

        const input = screen.getByPlaceholderText("Service name (VERV_SERVICE) or container name")
        fireEvent.change(input, {target: {value: "svc_one"}})
        fireEvent.click(screen.getByRole("button", {name: "Add"}))
        expect(screen.getByRole("alert")).toHaveTextContent("already in the list")

        fireEvent.change(input, {target: {value: "two words"}})
        fireEvent.click(screen.getByRole("button", {name: "Add"}))
        expect(screen.getByRole("alert")).toHaveTextContent("must not contain spaces")
        expect(currentItems()).toEqual(["svc_one"])
    })

    it("edits via row menu and cancels cleanly", () => {
        render(<Harness initial={["first_svc", "second_svc"]}/>)
        const row = screen.getByText("second_svc").closest("tr")
        expect(row).not.toBeNull()
        fireEvent.click(within(row as HTMLTableRowElement).getByRole("button", {name: "Open menu"}))
        fireEvent.click(screen.getByRole("button", {name: /Edit/}))

        const input = screen.getByPlaceholderText("Service name (VERV_SERVICE) or container name") as HTMLInputElement
        expect(input.value).toBe("second_svc")
        fireEvent.change(input, {target: {value: "renamed_svc"}})
        fireEvent.click(screen.getByRole("button", {name: "Save"}))
        expect(currentItems()).toEqual(["first_svc", "renamed_svc"])
    })

    it("deletes only after ConfirmDialog confirmation", () => {
        render(<Harness initial={["keep_svc", "drop_svc"]}/>)
        const row = screen.getByText("drop_svc").closest("tr") as HTMLTableRowElement
        fireEvent.click(within(row).getByRole("button", {name: "Open menu"}))
        fireEvent.click(screen.getByRole("button", {name: /Delete/}))

        expect(screen.getByText("Remove drop_svc?")).toBeTruthy()
        fireEvent.click(screen.getByRole("button", {name: "Cancel"}))
        expect(currentItems()).toEqual(["keep_svc", "drop_svc"])

        fireEvent.click(within(row).getByRole("button", {name: "Open menu"}))
        fireEvent.click(screen.getByRole("button", {name: /Delete/}))
        fireEvent.click(screen.getByRole("button", {name: "Delete"}))
        expect(currentItems()).toEqual(["keep_svc"])
    })
})
