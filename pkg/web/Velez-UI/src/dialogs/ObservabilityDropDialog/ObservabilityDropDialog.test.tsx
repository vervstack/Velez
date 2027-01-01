import {beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"

import ObservabilityDropDialog from "@/dialogs/ObservabilityDropDialog/ObservabilityDropDialog.tsx"
import Button from "@/components/base/Button.tsx"

const mocks = vi.hoisted(() => ({
    dropGrafana: vi.fn(),
    dropLoki: vi.fn(),
    closeDialog: vi.fn(),
    navigate: vi.fn(),
    catchGrpc: vi.fn(),
}))

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({CloseDialog: mocks.closeDialog, OpenDialog: vi.fn()}),
}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({
    useToaster: () => ({catchGrpc: mocks.catchGrpc, bake: vi.fn()}),
}))
vi.mock("@/processes/queries/grafana_aas.ts", () => ({
    useDropGrafanaInstanceMutation: () => ({mutateAsync: mocks.dropGrafana, isPending: false}),
}))
vi.mock("@/processes/queries/loki_aas.ts", () => ({
    useDropLokiInstanceMutation: () => ({mutateAsync: mocks.dropLoki, isPending: false}),
}))
vi.mock("@/processes/queries/victoria_metrics_aas.ts", () => ({
    useDropVictoriaMetricsInstanceMutation: () => ({mutateAsync: vi.fn(), isPending: false}),
}))
vi.mock("@/processes/queries/tempo_aas.ts", () => ({
    useDropTempoInstanceMutation: () => ({mutateAsync: vi.fn(), isPending: false}),
}))
vi.mock("react-router-dom", () => ({useNavigate: () => mocks.navigate}))
vi.mock("@vervstack/chures", async (importOriginal) => {
    const actual = await importOriginal<typeof import("@vervstack/chures")>()
    return {
        ...actual,
        ConfirmDialog: ({title, message, confirmLabel, onConfirm}: {
            title: string
            message: string
            confirmLabel: string
            onConfirm(): Promise<unknown>
        }) => (
            <div className="mock-confirm" role="dialog">
                <h2>{title}</h2>
                <p>{message}</p>
                <Button onClick={() => void onConfirm()}>{confirmLabel}</Button>
            </div>
        ),
    }
})

describe("ObservabilityDropDialog", () => {
    beforeEach(() => {
        vi.clearAllMocks()
        mocks.dropGrafana.mockResolvedValue({entityId: "grafana_main", action: "drop_grafana_instance"})
    })

    it("names bare instance, warns about data volume loss, drops full service name and navigates", async () => {
        render(<ObservabilityDropDialog engine="grafana" name="main" serviceName="grafana_main"/>)
        expect(screen.getByText("Drop Grafana instance?")).toBeInTheDocument()
        expect(screen.getByText(/instance main will be removed and its data volume permanently deleted/)).toBeInTheDocument()

        fireEvent.click(screen.getByRole("button", {name: "Drop"}))
        await waitFor(() => expect(mocks.dropGrafana).toHaveBeenCalledWith("grafana_main"))
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith("/grafana"))
        expect(mocks.closeDialog).toHaveBeenCalled()
        expect(mocks.dropLoki).not.toHaveBeenCalled()
    })

    it("surfaces drop errors via catchGrpc without navigating", async () => {
        const failure = new Error("task enqueue failed")
        mocks.dropGrafana.mockRejectedValueOnce(failure)
        render(<ObservabilityDropDialog engine="grafana" name="main" serviceName="grafana_main"/>)

        fireEvent.click(screen.getByRole("button", {name: "Drop"}))
        await waitFor(() => expect(mocks.catchGrpc).toHaveBeenCalledWith(failure))
        expect(mocks.navigate).not.toHaveBeenCalled()
    })
})
