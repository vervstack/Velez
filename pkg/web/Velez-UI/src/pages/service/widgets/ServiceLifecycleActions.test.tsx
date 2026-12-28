import {describe, it, expect, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"
import ServiceLifecycleActions from "./ServiceLifecycleActions"
import {DeploymentStatus} from "@/app/api/velez"

vi.mock("@/processes/queries/services.ts", () => ({GetServiceByNameQuery: () => ({data: {status: DeploymentStatus.RUNNING, labels: ["service-webserver"]}})}))
vi.mock("@/app/hooks/serviceUpgrade/UpgradeProgress.ts", () => ({useUpgradeProgress: () => ({isInFlight: false})}))
vi.mock("@/processes/queries/webserver.ts", () => ({useReloadWebServerMutation: () => ({isPending: false, mutateAsync: vi.fn()})}))

describe("ServiceLifecycleActions", () => {
    it("shows lifecycle actions in a dismissible chures split menu", () => {
        const {container} = render(<ServiceLifecycleActions serviceName="server"/>)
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
})
