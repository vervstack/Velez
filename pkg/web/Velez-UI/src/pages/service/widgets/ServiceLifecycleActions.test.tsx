import {beforeEach, describe, it, expect, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import {DeploymentStatus} from "@/app/api/velez"

import ServiceLifecycleActions from "./ServiceLifecycleActions"

const mocks = vi.hoisted(() => ({
    labels: ["service-webserver"] as string[],
    openDialog: vi.fn(),
}))

vi.mock("@/processes/queries/services.ts", () => ({
    GetServiceByNameQuery: () => ({data: {status: DeploymentStatus.RUNNING, labels: mocks.labels}}),
}))
vi.mock("@/app/hooks/serviceUpgrade/UpgradeProgress.ts", () => ({useUpgradeProgress: () => ({isInFlight: false})}))
vi.mock("@/processes/queries/webserver.ts", () => ({useReloadWebServerMutation: () => ({isPending: false, mutateAsync: vi.fn()})}))
vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({OpenDialog: mocks.openDialog, CloseDialog: vi.fn()}),
}))

describe("ServiceLifecycleActions", () => {
    beforeEach(() => {
        mocks.labels = ["service-webserver"]
        mocks.openDialog.mockClear()
    })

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

    it("shows Drop only for service-redis and opens RedisDropDialog", () => {
        mocks.labels = ["service-redis"]
        render(<ServiceLifecycleActions serviceName="redis_cache"/>)

        fireEvent.click(screen.getByLabelText("Service actions"))
        const dropOption = screen.getByRole("option", {name: "Drop"})
        fireEvent.mouseDown(dropOption)

        expect(mocks.openDialog).toHaveBeenCalledTimes(1)
        const opened = mocks.openDialog.mock.calls[0]?.[0] as {props: {serviceName: string}}
        expect(opened.props.serviceName).toBe("redis_cache")
    })
})
