import {afterEach, describe, expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"

import ServiceOverviewTab from "@/pages/service/widgets/ServiceOverviewTab.tsx"
import {
    GetServiceByNameQuery,
    ListDeploymentsByServiceNameQuery,
    useGetServiceAboutQuery,
} from "@/processes/queries/services.ts"

vi.mock("@/processes/queries/services.ts", () => ({
    GetServiceByNameQuery: vi.fn(),
    ListDeploymentsByServiceNameQuery: vi.fn(),
    useGetServiceAboutQuery: vi.fn(),
}))
vi.mock("@/processes/queries/networks.ts", () => ({useNetworkStatusQuery: () => ({data: {isClusterMode: false}})}))
vi.mock("@/widgets/service/PgConnectionSection/PgConnectionSection.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.tsx", () => ({
    default: ({serviceName}: {serviceName: string}) => <div className="mock-section" data-testid="obs-connection-section">{serviceName}</div>,
}))
vi.mock("@/widgets/service/ObservabilityConnectionSection/PostgresMetricsSection.tsx", () => ({
    default: ({serviceName}: {serviceName: string}) => <div className="mock-section" data-testid="pg-metrics-section">{serviceName}</div>,
}))
vi.mock("@/widgets/service/ServiceHero/ServiceHero.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/ObservabilityTools/ObservabilityTools.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/CronsSection/CronsSection.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/ResourcesSection/ResourcesSection.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/ServiceGraph/ServiceGraph.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/DeploymentHistory/DeploymentHistory.tsx", () => ({default: () => null}))
vi.mock("@/widgets/service/Vervonomicon/Vervonomicon.tsx", () => ({default: () => null}))
vi.mock("@/widgets/S3Credentials/S3Credentials.tsx", () => ({
    default: ({instanceName}: {instanceName: string}) => <div className="mock-section">S3 credentials for {instanceName}</div>,
}))

type ServiceQuery = ReturnType<typeof GetServiceByNameQuery>
type DeploymentsQuery = ReturnType<typeof ListDeploymentsByServiceNameQuery>
type AboutQuery = ReturnType<typeof useGetServiceAboutQuery>

function renderTab(serviceName: string, labels?: string[]) {
    vi.mocked(GetServiceByNameQuery).mockReturnValue(
        {data: {name: serviceName, labels}} as Partial<ServiceQuery> as ServiceQuery,
    )
    vi.mocked(ListDeploymentsByServiceNameQuery).mockReturnValue(
        {data: {deployments: []}} as Partial<DeploymentsQuery> as DeploymentsQuery
    )
    vi.mocked(useGetServiceAboutQuery).mockReturnValue({data: undefined} as Partial<AboutQuery> as AboutQuery)

    render(<ServiceOverviewTab serviceName={serviceName}/>)
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("ServiceOverviewTab", () => {
    it("does not show metrics and access placeholders", () => {
        renderTab("postgres_main")
        expect(screen.queryByText("Metrics — coming soon")).toBeNull()
        expect(screen.queryByText("Access — coming soon")).toBeNull()
    })

    it("shows history availability outside cluster mode", () => {
        renderTab("postgres_main")
        expect(screen.getByText("History")).toBeTruthy()
        expect(screen.getByText("Available in cluster mode")).toBeTruthy()
    })

    it("shows the S3 credentials block for an s3_ service", () => {
        renderTab("s3_tstd")

        expect(screen.getByText("S3 credentials for tstd")).toBeTruthy()
    })

    it("hides the S3 credentials block for a non-S3 service", () => {
        renderTab("postgres_main")

        expect(screen.queryByText(/S3 credentials for/)).toBeNull()
    })

    it("renders Postgres metrics section only for Postgres AAS services", () => {
        renderTab("postgres_main", ["service-pgaas"])
        expect(screen.getByTestId("pg-metrics-section")).toHaveTextContent("postgres_main")
    })

    it("does not render Postgres metrics section for non-Postgres services", () => {
        renderTab("grafana_main", ["service-grafana"])
        expect(screen.queryByTestId("pg-metrics-section")).toBeNull()
        expect(screen.getByTestId("obs-connection-section")).toHaveTextContent("grafana_main")
    })
})
