import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {MemoryRouter, useLocation} from "react-router-dom"

import ServiceLifecycleActions from "./ServiceLifecycleActions"
import {DeploymentStatus} from "@/app/api/velez"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"

const mocks = vi.hoisted(() => ({
    labels: ["service-webserver"] as string[],
    dropClickhouse: vi.fn().mockResolvedValue({entityId: "clickhouse_demo", action: "drop_clickhouse_instance"}),
    dropRedis: vi.fn().mockResolvedValue({entityId: "redis_cache", action: "drop_redis_instance"}),
    dropGrafana: vi.fn().mockResolvedValue({entityId: "grafana_main", action: "drop_grafana_instance"}),
    dropLoki: vi.fn().mockResolvedValue({entityId: "loki_main", action: "drop_loki_instance"}),
    dropVictoriaMetrics: vi.fn().mockResolvedValue({entityId: "victoriametrics_main", action: "drop_victoriametrics_instance"}),
    dropTempo: vi.fn().mockResolvedValue({entityId: "tempo_main", action: "drop_tempo_instance"}),
}))

vi.mock("@/processes/queries/services.ts", () => ({
    GetServiceByNameQuery: () => ({data: {status: DeploymentStatus.RUNNING, labels: mocks.labels}}),
}))
vi.mock("@/app/hooks/serviceUpgrade/UpgradeProgress.ts", () => ({useUpgradeProgress: () => ({isInFlight: false})}))
vi.mock("@/processes/queries/webserver.ts", () => ({useReloadWebServerMutation: () => ({isPending: false, mutateAsync: vi.fn()})}))
vi.mock("@/processes/queries/clickhouse.ts", () => ({
    DropClickhouseInstanceMutation: () => ({mutateAsync: mocks.dropClickhouse, isPending: false}),
}))
vi.mock("@/processes/queries/redis.ts", () => ({
    DropRedisInstanceMutation: () => ({mutateAsync: mocks.dropRedis, isPending: false}),
}))
vi.mock("@/processes/queries/grafana_aas.ts", () => ({
    useDropGrafanaInstanceMutation: () => ({mutateAsync: mocks.dropGrafana, isPending: false}),
}))
vi.mock("@/processes/queries/loki_aas.ts", () => ({
    useDropLokiInstanceMutation: () => ({mutateAsync: mocks.dropLoki, isPending: false}),
}))
vi.mock("@/processes/queries/victoria_metrics_aas.ts", () => ({
    useDropVictoriaMetricsInstanceMutation: () => ({mutateAsync: mocks.dropVictoriaMetrics, isPending: false}),
}))
vi.mock("@/processes/queries/tempo_aas.ts", () => ({
    useDropTempoInstanceMutation: () => ({mutateAsync: mocks.dropTempo, isPending: false}),
}))

function LocationProbe() {
    const location = useLocation()
    return <div data-testid="location">{location.pathname}</div>
}

afterEach(() => {
    mocks.labels = ["service-webserver"]
    mocks.dropClickhouse.mockClear()
    mocks.dropRedis.mockClear()
    mocks.dropGrafana.mockClear()
    mocks.dropLoki.mockClear()
    mocks.dropVictoriaMetrics.mockClear()
    mocks.dropTempo.mockClear()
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
        mocks.labels = ["service-clickhouse"]
        render(
            <MemoryRouter initialEntries={["/service/clickhouse_demo"]}>
                <ServiceLifecycleActions serviceName="clickhouse_demo"/>
                <Dialog/>
                <LocationProbe/>
            </MemoryRouter>,
        )

        fireEvent.click(screen.getByLabelText("Service actions"))
        const dropOption = screen.getByRole("option", {name: "Drop"})
        expect(dropOption).toBeTruthy()

        fireEvent.mouseDown(dropOption)
        expect(screen.getByText(/permanently deleted/i)).toBeTruthy()
        expect(screen.getByText(/quorum/i)).toBeTruthy()
        expect(screen.queryByText(/Drop Redis instance\?/i)).toBeNull()

        const dropButtons = screen.getAllByRole("button", {name: "Drop"})
        fireEvent.click(dropButtons[dropButtons.length - 1]!)

        await waitFor(() => expect(mocks.dropClickhouse).toHaveBeenCalledWith("clickhouse_demo"))
        expect(mocks.dropRedis).not.toHaveBeenCalled()
        await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/clickhouse"))
    })

    it("opens RedisDropDialog for service-redis, drops Redis and navigates to /redis", async () => {
        mocks.labels = ["service-redis"]
        render(
            <MemoryRouter initialEntries={["/service/redis_cache"]}>
                <ServiceLifecycleActions serviceName="redis_cache"/>
                <Dialog/>
                <LocationProbe/>
            </MemoryRouter>,
        )

        fireEvent.click(screen.getByLabelText("Service actions"))
        fireEvent.mouseDown(screen.getByRole("option", {name: "Drop"}))

        expect(screen.getByText(/Drop Redis instance\?/i)).toBeTruthy()
        expect(screen.getByText(/does not delete its master's data/i)).toBeTruthy()
        expect(screen.queryByText(/quorum/i)).toBeNull()

        const dropButtons = screen.getAllByRole("button", {name: "Drop"})
        fireEvent.click(dropButtons[dropButtons.length - 1]!)

        await waitFor(() => expect(mocks.dropRedis).toHaveBeenCalledWith("redis_cache"))
        expect(mocks.dropClickhouse).not.toHaveBeenCalled()
        await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/redis"))
    })

    it.each([
        ["service-grafana", "grafana_main", "Drop Grafana instance?", "dropGrafana", "/grafana"],
        ["service-loki", "loki_main", "Drop Loki instance?", "dropLoki", "/loki"],
        ["service-victoriametrics", "victoriametrics_main", "Drop VictoriaMetrics instance?", "dropVictoriaMetrics", "/victoria-metrics"],
        ["service-tempo", "tempo_main", "Drop Tempo instance?", "dropTempo", "/tempo"],
    ] as const)(
        "offers Drop for %s and navigates back to the engine list after confirmation",
        async (label, serviceName, title, mockKey, targetRoute) => {
            mocks.labels = [label]
            render(
                <MemoryRouter initialEntries={[`/service/${serviceName}`]}>
                    <ServiceLifecycleActions serviceName={serviceName}/>
                    <Dialog/>
                    <LocationProbe/>
                </MemoryRouter>,
            )

            fireEvent.click(screen.getByLabelText("Service actions"))
            fireEvent.mouseDown(screen.getByRole("option", {name: "Drop"}))

            expect(screen.getByText(title)).toBeTruthy()
            expect(screen.getByText(/data volume permanently deleted/i)).toBeTruthy()

            const dropButtons = screen.getAllByRole("button", {name: "Drop"})
            fireEvent.click(dropButtons[dropButtons.length - 1]!)

            await waitFor(() => expect(mocks[mockKey]).toHaveBeenCalledWith(serviceName))
            await waitFor(() => expect(screen.getByTestId("location").textContent).toBe(targetRoute))
        },
    )
})
