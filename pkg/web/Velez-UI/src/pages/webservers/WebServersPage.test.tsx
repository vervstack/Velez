import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {afterEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import type {ProvisioningTask} from "@/app/api/velez/velez_common.pb"
// eslint-disable-next-line @typescript-eslint/no-restricted-imports -- Provisioning status enum only
import {ProvisioningTaskStatus} from "@/app/api/velez/velez_common.pb"
import type {WebServer} from "@/app/api/velez/webserver_api.pb"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import WebServersPage from "@/pages/webservers/WebServersPage.tsx"
import {useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"
import {useListWebServersQuery} from "@/processes/queries/webserver.ts"

vi.mock("@/processes/queries/services.ts", () => ({useListOnboardingCandidatesQuery: vi.fn()}))
vi.mock("@/processes/queries/webserver.ts", () => ({
    useListWebServersQuery: vi.fn(),
    WEB_SERVERS_QUERY_KEY: ["web-servers"],
}))
vi.mock("@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx", () => ({
    openWebServerOnboardDialog: vi.fn(),
}))
vi.mock("@/pages/webservers/components/WebServerInstanceRow/WebServerInstanceRow.tsx", () => ({
    default: ({instance}: { instance: WebServer }) => <span>instance {instance.name}</span>,
}))
vi.mock("@/widgets/ProvisioningRow/ProvisioningRow.tsx", () => ({
    default: ({task}: { task: ProvisioningTask }) => <span>provisioning {task.entityId}</span>,
}))

type Query = ReturnType<typeof useListWebServersQuery>

function runningCreateTask(entityId: string): ProvisioningTask {
    return {taskId: "1", entityId, action: "create_webserver", status: ProvisioningTaskStatus.RUNNING}
}

function renderPage(query: Partial<Query>) {
    vi.mocked(useListOnboardingCandidatesQuery).mockReturnValue({data: [
        {containerId: "one", containerName: "nginx", serviceType: "webserver", environment: "prod"},
        {containerId: "two", containerName: "db", serviceType: "postgres"},
    ]} as ReturnType<typeof useListOnboardingCandidatesQuery>)
    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false, gcTime: 0}}})
    vi.mocked(useListWebServersQuery).mockReturnValue({refetch: vi.fn(), ...query} as Partial<Query> as Query)

    render(
        <QueryClientProvider client={queryClient}>
            <WebServersPage/>
        </QueryClientProvider>,
    )
}

function loaded(instances: WebServer[], provisioning: ProvisioningTask[] = []): Partial<Query> {
    return {data: {instances, provisioning}}
}

afterEach(() => {
    vi.clearAllMocks()
})

describe("WebServersPage", () => {
    it("shows the empty state when there are no instances and no provisioning tasks", () => {
        renderPage(loaded([]))

        expect(screen.getByRole("button", {name: "Let's create your first webserver"})).toBeInTheDocument()
    })

    it("renders instance rows with a count", () => {
        renderPage(loaded([{name: "main"}, {name: "edge"}]))

        expect(screen.getByText("instance main")).toBeInTheDocument()
        expect(screen.getByText("instance edge")).toBeInTheDocument()
        expect(screen.getByText("2 instances")).toBeInTheDocument()
    })

    it("renders a provisioning row and no empty state when only a create task exists", () => {
        renderPage(loaded([], [runningCreateTask("main")]))

        expect(screen.getByText("provisioning main")).toBeInTheDocument()
        expect(screen.queryByText("Let's create your first webserver")).not.toBeInTheDocument()
    })

    it("hides the real row of an instance that is still provisioning but keeps counting it", () => {
        renderPage(loaded([{name: "main"}, {name: "other"}], [runningCreateTask("main")]))

        expect(screen.queryByText("instance main")).not.toBeInTheDocument()
        expect(screen.getByText("instance other")).toBeInTheDocument()
        expect(screen.getByText("2 instances")).toBeInTheDocument()
    })

    it("shows a skeleton while loading", () => {
        renderPage({isLoading: true})

        expect(screen.queryByText("0 instances")).not.toBeInTheDocument()
        expect(screen.getByText("instances")).toHaveAttribute("aria-busy", "true")
    })

    it("opens the onboard wizard from the toolbar button", () => {
        renderPage(loaded([{name: "main"}]))

        fireEvent.click(screen.getByRole("button", {name: "Create webserver"}))

        expect(openWebServerOnboardDialog).toHaveBeenCalledOnce()
    })
    it("lists only webserver candidates and opens the selected container", () => {
        renderPage(loaded([]))
        expect(screen.getByText("nginx")).toBeInTheDocument()
        expect(screen.queryByText("db")).not.toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", {name: "Onboard"}))
        expect(openWebServerOnboardDialog).toHaveBeenCalledWith({containerName: "nginx", environment: ""})
    })

})
