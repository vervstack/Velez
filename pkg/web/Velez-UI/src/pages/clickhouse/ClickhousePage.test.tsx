import {expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import ClickhousePage from "./ClickhousePage.tsx"
import {ProvisioningTaskStatus} from "@/app/api/velez/velez_common.pb"

vi.mock("@/widgets/AvailableOnboardings/AvailableOnboardings.tsx", () => ({
    default: ({serviceType}: {serviceType?: string}) => <div data-testid="onboardings">{serviceType}</div>,
}))

vi.mock("@/processes/queries/clickhouse.ts", () => ({
    CLICKHOUSE_INSTANCES_QUERY_KEY: ["clickhouse-instances"],
    useListClickhouseInstancesQuery: () => ({
        data: {
            instances: [
                {name: "clickhouse_beta", displayName: "beta", shard: 1, replica: "clickhouse_beta", adminUsername: "default",
                    environment: "PROD", port: 8123},
                {name: "clickhouse_alpha", displayName: "alpha", shard: 1, replica: "clickhouse_alpha", adminUsername: "admin",
                    environment: "PROD", port: 8123, exposedPort: 18123},
                {name: "clickhouse_pending", displayName: "pending", shard: 1, environment: "PROD", port: 8123},
            ],
            provisioning: [
                {taskId: "1", entityId: "clickhouse_pending", action: "create_clickhouse_instance",
                    status: ProvisioningTaskStatus.RUNNING},
            ],
        },
        isLoading: false,
        isError: false,
    }),
}))

it("renders bare display names with shard/admin summaries and filters provisioning instances", () => {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
    render(<QueryClientProvider client={client}><MemoryRouter><ClickhousePage/></MemoryRouter></QueryClientProvider>)

    expect(screen.getByRole("link", {name: "alpha"})).toHaveAttribute("href", "/service/clickhouse_alpha")
    expect(screen.getByRole("link", {name: "beta"})).toHaveAttribute("href", "/service/clickhouse_beta")
    expect(screen.getByText("admin · 8123 → 18123")).toBeInTheDocument()
    expect(screen.queryByRole("link", {name: "pending"})).not.toBeInTheDocument()
    expect(screen.getByTestId("onboardings")).toHaveTextContent("clickhouse")
})
