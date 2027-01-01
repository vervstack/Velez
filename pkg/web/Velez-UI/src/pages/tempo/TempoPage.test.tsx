import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import {MemoryRouter, useLocation} from "react-router-dom"

import TempoPage from "@/pages/tempo/TempoPage.tsx"

const mocks = vi.hoisted(() => ({
    query: {data: undefined, isLoading: false, isError: false, error: undefined, refetch: vi.fn()} as Record<string, unknown>,
}))

vi.mock("@/processes/queries/tempo_aas.ts", () => ({
    TEMPO_INSTANCES_QUERY_KEY: ["tempo-instances"],
    useListTempoInstancesQuery: () => mocks.query,
}))
vi.mock("@/widgets/ProvisioningRow/ProvisioningRow.tsx", () => ({
    default: ({task}: {task: {entityId?: string}}) => <div className="mock-box" data-testid="provisioning-row">{task.entityId}</div>,
}))
vi.mock("@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx", () => ({
    default: () => <div>Create Tempo dialog</div>,
}))

function LocationProbe() {
    const location = useLocation()
    return <div className="mock-box" data-testid="location">{location.pathname}</div>
}

function renderPage() {
    render(
        <MemoryRouter initialEntries={["/tempo"]}>
            <TempoPage/>
            <LocationProbe/>
        </MemoryRouter>,
    )
}

afterEach(() => {
    mocks.query = {data: undefined, isLoading: false, isError: false, error: undefined, refetch: vi.fn()}
})

describe("TempoPage", () => {
    it("renders shared loading skeleton without create button", () => {
        mocks.query = {...mocks.query, isLoading: true}
        renderPage()
        expect(screen.getByTestId("instance-list-skeleton")).toBeInTheDocument()
        expect(screen.queryByRole("button", {name: "Create Tempo"})).toBeNull()
    })

    it("renders centered first-instance button with rocket icon when empty", () => {
        mocks.query = {...mocks.query, data: {instances: [], total: 0, provisioning: []}}
        renderPage()
        const createButton = screen.getByRole("button", {name: /Let's create your first Tempo instance/i})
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
                        name: "tempo_main",
                        serviceName: "tempo_main",
                        displayName: "main",
                        status: "running",
                        port: 3100,
                        exposedPort: 13100,
                        createdAt: "2026-12-01T00:00:00Z",
                    },
                    {name: "tempo_new", serviceName: "tempo_new", displayName: "new", status: "running"},
                ],
                total: 2,
                provisioning: [{taskId: "t1", entityId: "tempo_new", status: "RUNNING"}],
            },
        }
        renderPage()

        expect(screen.getByRole("link", {name: "main"})).toHaveAttribute("href", "/service/tempo_main")
        expect(screen.queryByRole("link", {name: "new"})).toBeNull()
        expect(screen.getByTestId("provisioning-row")).toHaveTextContent("tempo_new")
        expect(screen.getByText("running")).toBeInTheDocument()
        expect(screen.queryByText("Environment")).toBeNull()
        expect(screen.queryByText(/13100/)).toBeNull()
        expect(screen.queryByText(/3100/)).toBeNull()
        expect(screen.getByRole("button", {name: "Create Tempo"})).toBeInTheDocument()

        fireEvent.click(screen.getByRole("link", {name: "main"}))
        expect(screen.getByTestId("location")).toHaveTextContent("/service/tempo_main")
    })

})
