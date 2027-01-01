import {beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"

import GrafanaScreen from "@/dialogs/CreateServiceDialog/screens/GrafanaScreen/GrafanaScreen.tsx"

const mocks = vi.hoisted(() => ({
    mutateAsync: vi.fn(),
    closeDialog: vi.fn(),
    start: undefined as undefined | (() => Promise<unknown>),
}))

vi.mock("@/processes/queries/grafana_aas.ts", () => ({
    GRAFANA_INSTANCES_QUERY_KEY: ["grafana-instances"],
    useCreateGrafanaInstanceMutation: () => ({mutateAsync: mocks.mutateAsync, isPending: false}),
}))
vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({CloseDialog: mocks.closeDialog, OpenDialog: vi.fn()}),
}))
vi.mock("@/widgets/TaskProgressScreen/TaskProgressScreen.tsx", () => ({
    default: (props: {title: string; metaLine: string; start: () => Promise<unknown>}) => {
        mocks.start = props.start
        return <div className="mock-progress" data-testid="task-progress">{props.title}</div>
    },
}))

function renderScreen() {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    render(
        <QueryClientProvider client={client}>
            <GrafanaScreen onBusyChange={vi.fn()}/>
        </QueryClientProvider>,
    )
}

describe("GrafanaScreen", () => {
    beforeEach(() => {
        mocks.mutateAsync.mockReset().mockResolvedValue({entityId: "grafana_main", action: "create_grafana_instance"})
        mocks.closeDialog.mockClear()
        mocks.start = undefined
    })

    it("renders stack options checked by default and submits unchecked options and omitted port", async () => {
        renderScreen()

        for (const label of ["Loki", "VictoriaMetrics", "Tempo", "Alloy collector"]) {
            const box = screen.getByRole("checkbox", {name: label})
            expect(box).toBeChecked()
        }
        expect(screen.getByRole("checkbox", {name: "Expose port"})).toBeChecked()

        fireEvent.click(screen.getByRole("checkbox", {name: "Loki"}))
        expect(screen.getByRole("checkbox", {name: "Loki"})).not.toBeChecked()

        const nameInput = screen.getAllByRole("textbox")[0]!
        fireEvent.change(nameInput, {target: {value: "main"}})

        fireEvent.click(screen.getByRole("button", {name: "Create"}))
        expect(screen.getByTestId("task-progress")).toHaveTextContent("Creating Grafana")

        await mocks.start!()
        expect(mocks.mutateAsync).toHaveBeenCalledTimes(1)
        const payload = mocks.mutateAsync.mock.calls[0]?.[0]
        expect(payload).toEqual({
            name: "main",
            box: "small",
            isPortPublished: true,
            includeLoki: false,
            includeVictoriaMetrics: true,
            includeTempo: true,
            includeAlloy: true,
        })
        expect(payload).not.toHaveProperty("port")
        expect(payload).not.toHaveProperty("environment")
    })

    it("keeps Create disabled for invalid name", () => {
        renderScreen()
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
        fireEvent.change(screen.getAllByRole("textbox")[0]!, {target: {value: "Invalid Name"}})
        expect(screen.getByRole("button", {name: "Create"})).toBeDisabled()
    })
})
