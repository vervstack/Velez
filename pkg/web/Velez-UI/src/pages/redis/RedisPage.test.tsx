import {expect, it, vi} from "vitest"
import {render, screen} from "@testing-library/react"
import {MemoryRouter} from "react-router-dom"

import RedisPage from "@/pages/redis/RedisPage.tsx"

vi.mock("@/widgets/AvailableOnboardings/AvailableOnboardings.tsx", () => ({default: () => null}))

vi.mock("@/processes/queries/redis.ts", () => ({
    REDIS_INSTANCES_QUERY_KEY: ["redis-instances"],
    useListRedisInstancesQuery: () => ({
        data: {
            instances: [{
                name: "redis_app",
                displayName: "app",
                status: "running",
                environment: "PROD",
                port: 6379,
                exposedPort: 16379,
                role: "master",
                group: "app",
            }],
            total: 1,
            provisioning: [],
        },
        isLoading: false,
        isError: false,
        refetch: vi.fn(),
    }),
}))

it("shows bare display name linked to service page, environment and role/port summary", () => {
    render(<MemoryRouter><RedisPage/></MemoryRouter>)
    expect(screen.getByRole("link", {name: "app"})).toHaveAttribute("href", "/service/redis_app")
    expect(screen.getByText("PROD")).toBeInTheDocument()
    expect(screen.getByText(/master · app · 6379 → 16379/)).toBeInTheDocument()
    expect(screen.queryByText("redis_app")).not.toBeInTheDocument()
})
