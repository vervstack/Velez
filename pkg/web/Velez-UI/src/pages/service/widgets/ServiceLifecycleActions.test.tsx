import {describe, it, expect, vi, afterEach} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import ServiceLifecycleActions from "./ServiceLifecycleActions"
import {DeploymentStatus} from "@/app/api/velez"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"

let mockLabels: string[] = ["service-webserver"]
const mockDropInstance = vi.fn().mockResolvedValue({entityId: "clickhouse_demo", action: "drop_clickhouse_instance"})

vi.mock("@/processes/queries/services.ts", () => ({
    GetServiceByNameQuery: () => ({data: {status: DeploymentStatus.RUNNING, labels: mockLabels}}),
}))
vi.mock("@/app/hooks/serviceUpgrade/UpgradeProgress.ts", () => ({useUpgradeProgress: () => ({isInFlight: false})}))
vi.mock("@/processes/queries/webserver.ts", () => ({useReloadWebServerMutation: () => ({isPending: false, mutateAsync: vi.fn()})}))
vi.mock("@/processes/queries/clickhouse.ts", () => ({
    DropClickhouseInstanceMutation: () => ({mutateAsync: mockDropInstance, isPending: false}),
}))

afterEach(() => {
    mockLabels = ["service-webserver"]
    mockDropInstance.mockClear()
    useDialog.setState({children: null, IsClickOffClosesDialog: true})
})

describe("ServiceLifecycleActions", () => {
    it("shows lifecycle actions in a dismissible chures split menu", () => {
        const {container} = render(<MemoryRouter><ServiceLifecycleActions serviceName="server"/></MemoryRouter>)
        const restart = screen.getByText("Restart").closest("button")!
        expect(restart.querySelector("svg")).toBeTruthy()
        expect(screen.queryByText("Stop")).toBeNull()

        const chevron = screen.getByLabelText("Service actions")
        expect(chevron.querySelector("svg")).toBeTruthy()
        fireEvent.click(chevron)
        expect(screen.getByRole("option", {name: "Stop"})).toBeTruthy()
        expect(screen.getByRole("option", {name: "Reload"})).toBeTruthy()
        expect(screen.queryByText("Drop")).toBeNull()
        expect(screen.getByRole("option", {name: "Stop"}).querySelector("svg")).toBeTruthy()
        expect(container.querySelectorAll("button")).toHaveLength(2)

        fireEvent.click(chevron)
        expect(screen.queryByText("Stop")).toBeNull()

        fireEvent.click(chevron)
        fireEvent.keyDown(document, {key: "Escape"})
        expect(screen.queryByText("Stop")).toBeNull()

        fireEvent.click(chevron)
        fireEvent.mouseDown(document.body)
        expect(screen.queryByText("Stop")).toBeNull()
    })

    it("offers danger Drop for ClickHouse services with volume-loss confirmation dialog", async () => {
        mockLabels = ["service-clickhouse"]
        render(<MemoryRouter><ServiceLifecycleActions serviceName="clickhouse_demo"/><Dialog/></MemoryRouter>)

        fireEvent.click(screen.getByLabelText("Service actions"))
        const dropOption = screen.getByRole("option", {name: "Drop"})
        expect(dropOption).toBeTruthy()

        fireEvent.mouseDown(dropOption)
        expect(screen.getByText(/permanently deleted/i)).toBeTruthy()
        expect(screen.getByText(/quorum/i)).toBeTruthy()

        const dropButtons = screen.getAllByRole("button", {name: "Drop"})
        fireEvent.click(dropButtons[dropButtons.length - 1]!)

        await waitFor(() => expect(mockDropInstance).toHaveBeenCalledWith("clickhouse_demo"))
    })
})
