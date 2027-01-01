import {beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import ObservabilityConnectionSection
    from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.tsx"

const mocks = vi.hoisted(() => ({
    labels: ["service-grafana"] as string[] | undefined,
    grafanaData: undefined as Record<string, unknown> | undefined,
    lokiData: undefined as Record<string, unknown> | undefined,
    tempoData: undefined as Record<string, unknown> | undefined,
    grafanaHook: vi.fn(),
    lokiHook: vi.fn(),
    tempoHook: vi.fn(),
    vmHook: vi.fn(),
}))

vi.mock("@/processes/queries/services.ts", () => ({
    GetServiceByNameQuery: () => ({data: {labels: mocks.labels}}),
}))
vi.mock("@/processes/queries/grafana_aas.ts", () => ({
    useGetGrafanaInstanceCredentialsQuery: (name: string, enabled: boolean) => {
        mocks.grafanaHook(name, enabled)
        return {data: mocks.grafanaData, isLoading: false, isFetching: false, isError: false, refetch: vi.fn()}
    },
}))
vi.mock("@/processes/queries/loki_aas.ts", () => ({
    useGetLokiInstanceCredentialsQuery: (name: string, enabled: boolean) => {
        mocks.lokiHook(name, enabled)
        return {data: mocks.lokiData, isLoading: false, isFetching: false, isError: false, refetch: vi.fn()}
    },
}))
vi.mock("@/processes/queries/victoria_metrics_aas.ts", () => ({
    useGetVictoriaMetricsInstanceCredentialsQuery: (...args: unknown[]) => {
        mocks.vmHook(...args)
        return {data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn()}
    },
}))
vi.mock("@/processes/queries/tempo_aas.ts", () => ({
    useGetTempoInstanceCredentialsQuery: (name: string, enabled: boolean) => {
        mocks.tempoHook(name, enabled)
        return {data: mocks.tempoData, isLoading: false, isFetching: false, isError: false, refetch: vi.fn()}
    },
}))

describe("ObservabilityConnectionSection", () => {
    beforeEach(() => {
        mocks.labels = ["service-grafana"]
        mocks.grafanaData = {
            adminUsername: "admin",
            adminPassword: "super-secret-grafana-pw",
            internalEndpoint: "http://grafana_main:3000",
            externalEndpoint: "http://localhost:13000",
            browserUrl: "http://localhost:13000",
            vpnEndpoint: "http://grafana-vpn:3000",
        }
        mocks.lokiData = {internalEndpoint: "http://loki_main:3100"}
        mocks.tempoData = {
            internalEndpoint: "http://tempo_main:3200",
            otlpGrpcEndpoint: "tempo_main:4317",
            otlpHttpEndpoint: "http://tempo_main:4318",
        }
        vi.clearAllMocks()
    })

    it("masks Grafana admin password by default with Reveal/Hide and shows endpoints and Open Grafana link", () => {
        render(<ObservabilityConnectionSection serviceName="grafana_main"/>)

        expect(screen.getByText("admin")).toBeInTheDocument()
        expect(screen.queryByText("super-secret-grafana-pw")).toBeNull()
        expect(document.body.textContent).not.toContain("super-secret-grafana-pw")

        fireEvent.click(screen.getByRole("button", {name: "Reveal"}))
        expect(screen.getByText("super-secret-grafana-pw")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Hide"}))
        expect(screen.queryByText("super-secret-grafana-pw")).toBeNull()

        expect(screen.getByText("http://grafana_main:3000")).toBeInTheDocument()
        expect(screen.getByText("http://localhost:13000")).toBeInTheDocument()
        expect(screen.getByText("http://grafana-vpn:3000")).toBeInTheDocument()

        const link = screen.getByRole("link", {name: "Open Grafana"})
        expect(link).toHaveAttribute("href", "http://localhost:13000")
        expect(link).toHaveAttribute("target", "_blank")
        expect(link.getAttribute("rel")).toContain("noopener")
        expect(link.getAttribute("rel")).toContain("noreferrer")

        expect(mocks.lokiHook).not.toHaveBeenCalled()
        expect(mocks.tempoHook).not.toHaveBeenCalled()
    })

    it("renders Loki endpoints without password or username rows", () => {
        mocks.labels = ["service-loki"]
        render(<ObservabilityConnectionSection serviceName="loki_main"/>)

        expect(screen.getByText("http://loki_main:3100")).toBeInTheDocument()
        expect(screen.queryByText("Admin password")).toBeNull()
        expect(screen.queryByText("Admin username")).toBeNull()
        expect(mocks.lokiHook).toHaveBeenCalledWith("loki_main", true)
        expect(mocks.grafanaHook).not.toHaveBeenCalled()
    })

    it("renders Tempo OTLP gRPC and HTTP endpoints", () => {
        mocks.labels = ["service-tempo"]
        render(<ObservabilityConnectionSection serviceName="tempo_main"/>)

        expect(screen.getByText("OTLP gRPC endpoint")).toBeInTheDocument()
        expect(screen.getByText("tempo_main:4317")).toBeInTheDocument()
        expect(screen.getByText("OTLP HTTP endpoint")).toBeInTheDocument()
        expect(screen.getByText("http://tempo_main:4318")).toBeInTheDocument()
    })

    it("renders nothing and fetches no credentials for non-observability services", () => {
        mocks.labels = ["service-pgaas"]
        const {container} = render(<ObservabilityConnectionSection serviceName="pgaas_main"/>)

        expect(container).toBeEmptyDOMElement()
        expect(mocks.grafanaHook).not.toHaveBeenCalled()
        expect(mocks.lokiHook).not.toHaveBeenCalled()
        expect(mocks.vmHook).not.toHaveBeenCalled()
        expect(mocks.tempoHook).not.toHaveBeenCalled()
    })
})
