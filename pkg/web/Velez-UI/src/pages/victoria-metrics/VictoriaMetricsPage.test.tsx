import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import {MemoryRouter, useLocation} from "react-router-dom"

import VictoriaMetricsPage from "@/pages/victoria-metrics/VictoriaMetricsPage.tsx"

const mocks = vi.hoisted(() => ({
    query: {data: undefined, isLoading: false, isError: false, error: undefined, refetch: vi.fn()} as Record<string, unknown>,
}))

vi.mock("@/processes/queries/victoria_metrics_aas.ts", () => ({
    VICTORIAMETRICS_INSTANCES_QUERY_KEY: ["victoriametrics-instances"],
    useListVictoriaMetricsInstancesQuery: () => mocks.query,
}))
vi.mock("@/widgets/ProvisioningRow/ProvisioningRow.tsx", () => ({
    default: ({task}: {task: {entityId?: string}}) => <div className="mock-box" data-testid="provisioning-row">{task.entityId}</div>,
}))
vi.mock("@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx", () => ({
    default: () => <div>Create VictoriaMetrics dialog</div>,
}))

function LocationProbe() {
    const location = useLocation()
    return <div className="mock-box" data-testid="location">{location.pathname}</div>
}

function renderPage() {
    render(
        <MemoryRouter initialEntries={["/victoria-metrics"]}>
            <VictoriaMetricsPage/>
            <LocationProbe/>
        </MemoryRouter>,
    )
}

afterEach(() => {
    mocks.query = {data: undefined, isLoading: false, isError: false, error: undefined, refetch: vi.fn()}
})

describe("VictoriaMetricsPage", () => {
    it("renders shared loading skeleton without create button", () => {
        mocks.query = {...mocks.query, isLoading: true}
        renderPage()
        expect(screen.getByTestId("instance-list-skeleton")).toBeInTheDocument()
        expect(screen.queryByRole("button", {name: "Create VictoriaMetrics"})).toBeNull()
    })

    it("renders centered first-instance button with rocket icon when empty", () => {
        mocks.query = {...mocks.query, data: {instances: [], total: 0, provisioning: []}}
        renderPage()
        const createButton = screen.getByRole("button", {name: /Let's create your first VictoriaMetrics instance/i})
        expect(createButton).toBeInTheDocument()
        expect(createButton.querySelector("svg")).toBeTruthy()
        expect(screen.queryByText("Environment")).toBeNull()
    })

    it("links bare display name to full service name, hides ports and filters provisioning instances", () => {
        mocks.query = {
            ...mocks.query,
            data: {
                instances: [
                    {
                        name: "victoriametrics_main",
                        serviceName: "victoriametrics_main",
                        displayName: "main",
                        status: "running",
                        port: 3100,
                        exposedPort: 13100,
                        createdAt: "2026-12-01T00:00:00Z",
                    },
                    {
                        name: "victoriametrics_new",
                        serviceName: "victoriametrics_new",
                        displayName: "new",
                        status: "running",
                    },
                ],
                total: 2,
                provisioning: [{taskId: "t1", entityId: "victoriametrics_new", status: "RUNNING"}],
            },
        }
        renderPage()

        expect(screen.getByRole("link", {name: "main"})).toHaveAttribute("href", "/service/victoriametrics_main")
        expect(screen.queryByRole("link", {name: "new"})).toBeNull()
        expect(screen.getByTestId("provisioning-row")).toHaveTextContent("victoriametrics_new")
        expect(screen.getByText("running")).toBeInTheDocument()
        expect(screen.queryByText("Environment")).toBeNull()
        expect(screen.queryByText(/13100/)).toBeNull()
        expect(screen.queryByText(/3100/)).toBeNull()
        expect(screen.getByRole("button", {name: "Create VictoriaMetrics"})).toBeInTheDocument()

        fireEvent.click(screen.getByRole("link", {name: "main"}))
        expect(screen.getByTestId("location")).toHaveTextContent("/service/victoriametrics_main")
    })

})
