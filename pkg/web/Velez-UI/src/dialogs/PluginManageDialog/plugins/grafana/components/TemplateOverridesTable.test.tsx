import {useState} from "react"
import {fireEvent, render, screen, within} from "@testing-library/react"
import {describe, expect, it} from "vitest"

import TemplateOverridesTable from "@/dialogs/PluginManageDialog/plugins/grafana/components/TemplateOverridesTable.tsx"

function Harness({initial}: {initial: Record<string, string>}) {
    const [overrides, setOverrides] = useState(initial)
    return (
        <>
            <output data-testid="overrides-json">{JSON.stringify(overrides)}</output>
            <TemplateOverridesTable title="Metrics" overrides={overrides} onChange={setOverrides}/>
        </>
    )
}

function currentOverrides(): Record<string, string> {
    return JSON.parse(screen.getByTestId("overrides-json").textContent ?? "{}") as Record<string, string>
}

describe("TemplateOverridesTable", () => {
    it("renders friendly service labels and derived label keys", () => {
        render(<Harness initial={{"service-pgaas": "/d/pg?var-service={{service}}"}}/>)
        expect(screen.getByText("Postgres")).toBeTruthy()
        expect(screen.getByText("service-pgaas")).toBeTruthy()
        expect(screen.getByTitle("/d/pg?var-service={{service}}")).toBeTruthy()
    })

    it("adds an override via + dialog choosing type in dropdown and validating URL prefix", () => {
        render(<Harness initial={{"service-pgaas": "/d/pg"}}/>)
        fireEvent.click(screen.getByLabelText("Add Metrics type override"))

        expect(screen.getByText("Add Metrics override")).toBeTruthy()
        const dropdownButton = screen.getByRole("button", {name: "Generic app"})
        fireEvent.click(dropdownButton)
        fireEvent.mouseDown(screen.getByText("S3"))

        const input = screen.getByPlaceholderText("/d/dashboard/uid?var-service={{service}}")
        fireEvent.change(input, {target: {value: "invalid-template"}})
        fireEvent.click(screen.getByRole("button", {name: "Add"}))
        expect(screen.getByText(/URL template must start with/)).toBeTruthy()
        expect(currentOverrides()).toEqual({"service-pgaas": "/d/pg"})

        fireEvent.change(input, {target: {value: "/d/s3?var-service={{service}}"}})
        fireEvent.click(screen.getByRole("button", {name: "Add"}))
        expect(currentOverrides()).toEqual({
            "service-pgaas": "/d/pg",
            "service-s3": "/d/s3?var-service={{service}}",
        })
    })

    it("edits and deletes an override only via row menu with confirmation on delete", () => {
        render(<Harness initial={{"service-redis": "/d/redis"}}/>)
        const row = screen.getByText("service-redis").closest("tr") as HTMLTableRowElement
        fireEvent.click(within(row).getByRole("button", {name: "Open menu"}))
        fireEvent.click(screen.getByRole("button", {name: /Edit/}))

        const input = screen.getByPlaceholderText("/d/dashboard/uid?var-service={{service}}")
        fireEvent.change(input, {target: {value: "https://grafana.example.com/d/redis"}})
        fireEvent.click(screen.getByRole("button", {name: "Save"}))
        expect(currentOverrides()["service-redis"]).toBe("https://grafana.example.com/d/redis")

        fireEvent.click(within(row).getByRole("button", {name: "Open menu"}))
        fireEvent.click(screen.getByRole("button", {name: /Delete/}))
        fireEvent.click(screen.getByRole("button", {name: "Delete"}))
        expect(currentOverrides()).toEqual({})
    })
})
