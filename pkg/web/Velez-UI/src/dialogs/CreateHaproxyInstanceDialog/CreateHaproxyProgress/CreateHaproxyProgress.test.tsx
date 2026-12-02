import {fireEvent, render, screen} from "@testing-library/react"
import {describe, expect, it, vi} from "vitest"

import CreateHaproxyProgress
    from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyProgress/CreateHaproxyProgress.tsx"
import {initialContext} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"

interface ProgressMockProps {
    metaLine: string
    onBack?(): void
    formatError?(message: string): string
}

vi.mock("@tanstack/react-query", () => ({
    useQueryClient: () => ({invalidateQueries: vi.fn()}),
}))

vi.mock("@/processes/queries/haproxy.ts", () => ({
    HAPROXY_INSTANCES_QUERY_KEY: ["haproxy"],
    useCreateHaproxyInstanceMutation: () => ({mutateAsync: vi.fn()}),
}))

vi.mock("@/widgets/TaskProgressScreen/TaskProgressScreen.tsx", () => ({
    default: (props: ProgressMockProps) => (
        <div>
            <span>{props.metaLine}</span>
            <span>{props.formatError?.("task failed: Port 15432 is already in use: deployment details")}</span>
            <button onClick={props.onBack}>Back to form</button>
        </div>
    ),
}))

describe("HAProxy creation errors", () => {
    it("formats publishing errors and returns to the preserved form context", () => {
        const onBack = vi.fn()
        const context = {...initialContext, name: "proxy", box: "large" as const, isPortExposed: true, port: "15432"}

        render(<CreateHaproxyProgress context={context} onClose={vi.fn()} onBack={onBack}/>)

        expect(screen.getByText("proxy")).toBeInTheDocument()
        expect(screen.getByText("Port 15432 is already in use")).toBeInTheDocument()

        fireEvent.click(screen.getByRole("button", {name: "Back to form"}))
        expect(onBack).toHaveBeenCalledOnce()
        expect(context).toMatchObject({name: "proxy", box: "large", isPortExposed: true, port: "15432"})
    })
})
