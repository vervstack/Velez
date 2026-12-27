import {describe, it, expect, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import ServiceLifecycleActions from "./ServiceLifecycleActions"
import {DeploymentStatus} from "@/app/api/velez"

vi.mock("@/processes/queries/services.ts", () => ({GetServiceByNameQuery: () => ({data: {status: DeploymentStatus.RUNNING, labels: ["service-webserver"]}})}))
vi.mock("@/app/hooks/serviceUpgrade/UpgradeProgress.ts", () => ({useUpgradeProgress: () => ({isInFlight: false})}))
vi.mock("@/processes/queries/webserver.ts", () => ({useReloadWebServerMutation: () => ({isPending: false})}))

describe("ServiceLifecycleActions", () => {
    it("shows lifecycle actions in a dismissible split menu", () => {
        render(<ServiceLifecycleActions serviceName="server"/>)
        expect(screen.getByText("Restart")).toBeTruthy()
        expect(screen.queryByText("Stop")).toBeNull()
        fireEvent.click(screen.getByLabelText("Service actions"))
        expect(screen.getByText("Stop")).toBeTruthy()
        expect(screen.getByText("Reload")).toBeTruthy()
        expect(screen.queryByText("Drop")).toBeNull()
        fireEvent.keyDown(document, {key: "Escape"})
        expect(screen.queryByText("Stop")).toBeNull()
        fireEvent.click(screen.getByLabelText("Service actions"))
        fireEvent.mouseDown(document.body)
        expect(screen.queryByText("Stop")).toBeNull()
    })
})
