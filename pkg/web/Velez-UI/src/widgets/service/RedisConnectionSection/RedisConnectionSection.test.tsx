import {beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import RedisConnectionSection from "./RedisConnectionSection.tsx"

const mocks = vi.hoisted(() => ({
    data: undefined as Record<string, unknown> | undefined,
    refetch: vi.fn(),
}))

vi.mock("@/processes/queries/redis.ts", () => ({
    GetRedisInstanceCredentialsQuery: () => ({
        data: mocks.data,
        isFetching: false,
        isError: false,
        refetch: mocks.refetch,
    }),
    useGetRedisTopologyQuery: () => ({
        data: {
            group: "app",
            currentMasterEndpoint: "redis_app:6379",
            nodes: [
                {name: "redis_app", displayName: "app", role: "master", endpoint: "redis_app:6379", status: "running"},
            ],
        },
        isLoading: false,
        isError: false,
        refetch: vi.fn(),
    }),
}))

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({OpenDialog: vi.fn(), CloseDialog: vi.fn()}),
}))

describe("RedisConnectionSection", () => {
    beforeEach(() => {
        mocks.data = undefined
        mocks.refetch.mockClear()
    })

    it("fetches credentials only on click and masks password until Reveal", () => {
        mocks.data = undefined
        const {rerender} = render(<RedisConnectionSection serviceName="redis_app"/>)
        fireEvent.click(screen.getByText("Load credentials"))
        expect(mocks.refetch).toHaveBeenCalledTimes(1)

        mocks.data = {
            adminPassword: "super-secret-redis-pw",
            internalEndpoint: "redis_app:6379",
            currentMasterEndpoint: "redis_app:6379",
        }
        rerender(<RedisConnectionSection serviceName="redis_app"/>)

        expect(screen.queryByText("super-secret-redis-pw")).toBeNull()
        fireEvent.click(screen.getByText("Reveal"))
        expect(screen.getByText("super-secret-redis-pw")).toBeInTheDocument()
        expect(screen.getAllByText("redis_app:6379").length).toBeGreaterThan(0)
        expect(screen.getByText("Add node")).toBeInTheDocument()
    })
})
