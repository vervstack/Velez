import {describe, it, expect, vi} from "vitest"
import {fireEvent, render, screen, within} from "@testing-library/react"
import PgDatabaseReplicateDialog from "./PgDatabaseReplicateDialog"

vi.mock("@/processes/queries/pg_instances.ts", () => ({useListPgInstancesQuery: () => ({data: {instances: [{name: "first"}, {name: "second"}]}})}))
vi.mock("@/widgets/TaskProgressScreen/TaskProgressScreen.tsx", () => ({default: () => <div>Task started</div>}))

describe("PgDatabaseReplicateDialog", () => {
    it("preselects the source and lets the user change it", () => {
        render(<PgDatabaseReplicateDialog initialSourceInstanceId="first"/>)
        const source = screen.getByText("Source").closest("section")!
        const target = screen.getByText("Target").closest("section")!
        expect(within(source).getByText("first").className).toContain("primary")
        fireEvent.click(within(source).getByText("second"))
        expect(within(source).getByText("second").className).toContain("primary")
        fireEvent.click(within(target).getByText("first"))
        fireEvent.click(screen.getByText("Replicate"))
        expect(screen.getByText("Task started")).toBeTruthy()
    })
})
