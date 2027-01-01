import {beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, within} from "@testing-library/react"
import type {ReactNode} from "react"

import Button from "@/components/base/Button.tsx"
import PostgresMetricsSection from "@/widgets/service/ObservabilityConnectionSection/PostgresMetricsSection.tsx"

const mocks = vi.hoisted(() => ({
    obsData: undefined as Record<string, unknown> | undefined,
    mutateAsync: vi.fn(),
    openDialog: vi.fn(),
    openedNode: undefined as ReactNode,
}))

vi.mock("@/processes/queries/pg_metrics_exporter.ts", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@/processes/queries/pg_metrics_exporter.ts")>()
    return {
        ...actual,
        useGetServiceObservabilityQuery: () => ({data: mocks.obsData, isLoading: false, refetch: vi.fn()}),
        useSetPostgresMetricsExporterMutation: () => ({mutateAsync: mocks.mutateAsync, isPending: false}),
    }
})
vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({
        OpenDialog: (node: ReactNode) => {
            mocks.openedNode = node
            mocks.openDialog(node)
        },
        CloseDialog: vi.fn(),
    }),
}))
vi.mock("@/widgets/TaskProgressScreen/TaskProgressScreen.tsx", () => ({
    default: (props: {title: string; start: () => Promise<unknown>}) => (
        <div className="mock-progress" data-testid="task-progress">
            <span>{props.title}</span>
            <Button onClick={() => void props.start()}>start-task</Button>
        </div>
    ),
}))

describe("PostgresMetricsSection", () => {
    beforeEach(() => {
        mocks.obsData = {observability: {metricsPort: 0}}
        mocks.mutateAsync.mockReset().mockResolvedValue({entityId: "pgaas_main", action: "set_pg_metrics"})
        mocks.openDialog.mockClear()
        mocks.openedNode = undefined
    })

    it("confirms enabling and passes postgresServiceName and enabled=true to mutation", async () => {
        render(<PostgresMetricsSection serviceName="pgaas_main"/>)
        fireEvent.click(screen.getByRole("button", {name: "Enable Postgres metrics"}))
        expect(mocks.openDialog).toHaveBeenCalledTimes(1)

        render(<>{mocks.openedNode}</>)
        const dialog = screen.getByRole("dialog")
        expect(dialog).toHaveTextContent("postgres_exporter")
        expect(dialog).toHaveTextContent("recreated")

        fireEvent.click(within(dialog).getByRole("button", {name: "Enable"}))
        fireEvent.click(screen.getByText("start-task"))
        await vi.waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledWith({
            postgresServiceName: "pgaas_main",
            enabled: true,
        }))
    })

    it("confirms disabling when metrics port is enabled and passes enabled=false", async () => {
        mocks.obsData = {observability: {metricsPort: 9187}}
        render(<PostgresMetricsSection serviceName="pgaas_main"/>)

        fireEvent.click(screen.getByRole("button", {name: "Disable Postgres metrics"}))
        render(<>{mocks.openedNode}</>)
        const dialog = screen.getByRole("dialog")
        expect(dialog).toHaveTextContent("Disable Postgres metrics?")

        fireEvent.click(within(dialog).getByRole("button", {name: "Disable"}))
        fireEvent.click(screen.getByText("start-task"))
        await vi.waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledWith({
            postgresServiceName: "pgaas_main",
            enabled: false,
        }))
    })
})
