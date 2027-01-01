import {describe, expect, it, vi, beforeEach} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import RedisDropDialog from "@/dialogs/RedisDropDialog/RedisDropDialog.tsx"

const mocks = vi.hoisted(() => ({
    mutateAsync: vi.fn(),
    closeDialog: vi.fn(),
    navigate: vi.fn(),
}))

vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({
    useDialog: () => ({CloseDialog: mocks.closeDialog, OpenDialog: vi.fn()}),
}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({
    useToaster: () => ({catchGrpc: vi.fn(), bake: vi.fn()}),
}))
vi.mock("@/processes/queries/redis.ts", () => ({
    DropRedisInstanceMutation: () => ({mutateAsync: mocks.mutateAsync, isPending: false}),
}))
vi.mock("react-router-dom", () => ({useNavigate: () => mocks.navigate}))
vi.mock("@vervstack/chures", () => ({
    ConfirmDialog: ({message, confirmLabel, onConfirm}: {
        message: string
        confirmLabel: string
        onConfirm(): Promise<unknown>
    }) => (
        <div>
            <p>{message}</p>
            <button onClick={() => void onConfirm()}>{confirmLabel}</button>
        </div>
    ),
}))

describe("RedisDropDialog", () => {
    beforeEach(() => {
        mocks.mutateAsync.mockReset().mockResolvedValue({entityId: "redis_cache", action: "drop_redis_instance"})
        mocks.closeDialog.mockClear()
        mocks.navigate.mockClear()
    })

    it("warns about volume deletion and master safety, then drops and navigates to /redis", async () => {
        render(<RedisDropDialog serviceName="redis_cache"/>)
        expect(screen.getByText(/data volume permanently deleted/i)).toBeInTheDocument()
        expect(screen.getByText(/does not delete its master's data/i)).toBeInTheDocument()

        fireEvent.click(screen.getByText("Drop"))
        await vi.waitFor(() => expect(mocks.mutateAsync).toHaveBeenCalledWith("redis_cache"))
        await vi.waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith("/redis"))
        expect(mocks.closeDialog).toHaveBeenCalled()
    })
})
