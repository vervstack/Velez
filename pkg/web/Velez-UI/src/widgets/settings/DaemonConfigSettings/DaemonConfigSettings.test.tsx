import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {
    SaveDaemonConfigMutation,
    SetupDaemonConfigMutation,
    useGetDaemonConfigQuery,
} from "@/processes/queries/settings.ts"
import DaemonConfigSettings from "@/widgets/settings/DaemonConfigSettings/DaemonConfigSettings.tsx"

vi.mock("@/processes/queries/settings.ts", () => ({
    useGetDaemonConfigQuery: vi.fn(),
    SetupDaemonConfigMutation: vi.fn(),
    SaveDaemonConfigMutation: vi.fn(),
}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({useToaster: vi.fn()}))

type QueryType = ReturnType<typeof useGetDaemonConfigQuery>
type SetupMutationType = ReturnType<typeof SetupDaemonConfigMutation>
type SaveMutationType = ReturnType<typeof SaveDaemonConfigMutation>

function renderWidget(queryData?: {isMounted?: boolean, content?: string}) {
    const refetch = vi.fn()
    const setupMutate = vi.fn()
    const saveMutate = vi.fn()
    const catchGrpc = vi.fn()

    vi.mocked(useGetDaemonConfigQuery).mockReturnValue(
        {data: queryData, refetch, isLoading: false, isError: false} as unknown as QueryType,
    )
    vi.mocked(SetupDaemonConfigMutation).mockReturnValue(
        {mutate: setupMutate, isPending: false} as unknown as SetupMutationType,
    )
    vi.mocked(SaveDaemonConfigMutation).mockReturnValue(
        {mutate: saveMutate, isPending: false} as unknown as SaveMutationType,
    )
    vi.mocked(useToaster).mockReturnValue({catchGrpc, bake: vi.fn()} as unknown as ReturnType<typeof useToaster>)

    render(<DaemonConfigSettings/>)
    return {setupMutate, saveMutate}
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("DaemonConfigSettings", () => {
    it("shows Setup now when daemon.json is not mounted and starts setup after confirmation", () => {
        const {setupMutate} = renderWidget({isMounted: false, content: ""})

        fireEvent.click(screen.getByRole("button", {name: "Setup now"}))
        expect(screen.getByRole("button", {name: "Restart Velez"})).toBeInTheDocument()

        fireEvent.click(screen.getByRole("button", {name: "Restart Velez"}))
        expect(setupMutate).toHaveBeenCalledTimes(1)
    })

    it("renders the editor with mounted content and blocks invalid JSON on save", () => {
        const {saveMutate} = renderWidget({isMounted: true, content: '{"log-driver":"json-file"}'})

        const editor = screen.getByLabelText("daemon.json content")
        expect(editor).toHaveValue('{"log-driver":"json-file"}')

        fireEvent.change(editor, {target: {value: "{bad"}})
        fireEvent.click(screen.getByRole("button", {name: "Save"}))

        expect(saveMutate).not.toHaveBeenCalled()
        expect(screen.getByRole("alert")).toHaveTextContent(/not valid JSON/)
    })

    it("saves valid JSON edits", () => {
        const {saveMutate} = renderWidget({isMounted: true, content: "{}"})

        fireEvent.change(screen.getByLabelText("daemon.json content"), {target: {value: '{"mtu":1400}'}})
        fireEvent.click(screen.getByRole("button", {name: "Save"}))

        expect(saveMutate).toHaveBeenCalledWith('{"mtu":1400}', expect.any(Object))
    })
})
