import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor, within} from "@testing-library/react"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import type {ObservabilityConfig} from "@/processes/api/observability.ts"
import {observabilityService} from "@/processes/api/observability.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import GrafanaPluginForm from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.tsx"

const mocks = vi.hoisted(() => ({
    updateMutateAsync: vi.fn(),
    deployMutateAsync: vi.fn(),
    refetchConfig: vi.fn(),
    config: undefined as ObservabilityConfig | undefined,
    instances: [] as {serviceName?: string; displayName?: string; name?: string}[],
}))

vi.mock("@/processes/queries/observability.ts", () => ({
    OBSERVABILITY_CONFIG_QUERY_KEY: ["observability-config"],
    PLUGINS_QUERY_KEY: ["plugins"],
    VELEZ_GRAFANA_OPTIONS_KEY: ["velez-grafana-options"],
    useObservabilityConfigQuery: () => ({
        data: {config: mocks.config},
        isLoading: false,
        isError: false,
        refetch: mocks.refetchConfig,
    }),
    useVelezGrafanaInstancesQuery: () => ({data: {instances: mocks.instances}, isLoading: false}),
    useVelezLokiInstancesQuery: () => ({data: {instances: []}, isLoading: false}),
    useVelezVictoriaMetricsInstancesQuery: () => ({data: {instances: []}, isLoading: false}),
    useVelezTempoInstancesQuery: () => ({data: {instances: []}, isLoading: false}),
    UpdateObservabilityConfigMutation: () => ({mutateAsync: mocks.updateMutateAsync, isPending: false}),
    DeployGrafanaStackMutation: () => ({mutateAsync: mocks.deployMutateAsync, isPending: false}),
}))

interface StubProgressProps {
    metaLine: string
    start: () => Promise<unknown>
    onSuccess?: () => void
    onClose: () => void
    onBack?: () => void
}

vi.mock("@/widgets/TaskProgressScreen/TaskProgressScreen.tsx", () => ({
    default: (props: StubProgressProps) => (
        <div className="stubTaskProgress" data-testid="task-progress" data-meta={props.metaLine}>
            <button type="button" onClick={() => { void props.start().then(() => props.onSuccess?.()) }}>run-stub</button>
            {props.onBack && <button type="button" onClick={props.onBack}>back-stub</button>}
        </div>
    ),
}))

function switchByLabel(label: string): HTMLElement {
    const labelEl = screen.getByText(label)
    const toggleButton = labelEl.parentElement?.querySelector('button[role="switch"]')
    if (!toggleButton) throw new Error(`Switch not found for ${label}`)
    return toggleButton as HTMLElement
}

function renderForm() {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}, mutations: {retry: false}}})
    return render(
        <QueryClientProvider client={client}>
            <GrafanaPluginForm/>
        </QueryClientProvider>,
    )
}

describe("GrafanaPluginForm", () => {
    beforeEach(() => {
        vi.clearAllMocks()
        useDialog.setState({children: null})
        useToaster.setState({toasts: []})
        mocks.config = {
            grafanaLink: {source: "instance", serviceName: "grafana_main"},
            metricsLink: {source: "instance", serviceName: "vm_main"},
            tracesLink: {source: "external", externalUrl: "https://tempo.example.com"},
            logsLink: {source: "none"},
            metricsTemplates: {defaultUrl: "/d/custom-metrics?var-service={{service}}", typeOverrides: {"service-pgaas": "/d/pg?var-service={{service}}"}},
            logsTemplates: {defaultUrl: "/explore?left=loki", typeOverrides: {}},
            tracesTemplates: {defaultUrl: "/explore?left=tempo", typeOverrides: {}},
            logScrape: {scrapeByDefault: true, allow: ["allow_svc"], deny: ["deny_svc"]},
        }
        mocks.instances = [{serviceName: "grafana_main", name: "grafana_main", displayName: "Main Grafana"}]
        mocks.updateMutateAsync.mockResolvedValue({config: mocks.config})
        mocks.deployMutateAsync.mockResolvedValue({entityId: "deploy-1", action: "grafana_stack"})
        mocks.refetchConfig.mockResolvedValue({data: {config: mocks.config}})
    })

    afterEach(() => {
        vi.restoreAllMocks()
    })

    it("renders all four sections with config values loaded into inputs and lists", () => {
        renderForm()
        for (const heading of ["Grafana connection", "Deploy Grafana stack", "Dashboard & drilldown links", "Log collection (Alloy)"]) {
            expect(screen.getByText(heading)).toBeTruthy()
        }
        const metricsInput = screen.getByPlaceholderText("/d/velez-service-overview/velez-service-overview?var-service={{service}}") as HTMLInputElement
        expect(metricsInput.value).toBe("/d/custom-metrics?var-service={{service}}")
        expect(screen.getByText("allow_svc")).toBeTruthy()
        expect(screen.getByText("deny_svc")).toBeTruthy()
        expect(screen.getByText("Linked to Velez Grafana instance: grafana_main")).toBeTruthy()
        expect(switchByLabel("Scrape newly created and unlisted containers by default").getAttribute("aria-checked")).toBe("true")
    })

    it("switches to external URL, runs Ping and shows reachable and failure feedback", async () => {
        const pingSpy = vi.spyOn(observabilityService, "pingTarget")
            .mockResolvedValueOnce({ok: true, message: "HTTP 200", checkedUrl: "https://ext-grafana.example.com"})
            .mockResolvedValueOnce({ok: false, message: "connection refused", checkedUrl: "https://ext-grafana.example.com"})
        renderForm()

        fireEvent.click(screen.getByRole("radio", {name: "External URL"}))
        const grafanaSection = screen.getByTestId("grafana-link-fields")
        const urlInput = within(grafanaSection).getByPlaceholderText("https://grafana.example.com")
        fireEvent.change(urlInput, {target: {value: "https://ext-grafana.example.com"}})

        const pingButton = within(grafanaSection).getByRole("button", {name: "Ping"})
        fireEvent.click(pingButton)
        await screen.findByText(/Reachable/)
        expect(pingSpy).toHaveBeenNthCalledWith(1, {url: "https://ext-grafana.example.com", kind: "grafana"})

        fireEvent.click(pingButton)
        await screen.findByText(/connection refused/)
        expect(pingSpy).toHaveBeenCalledTimes(2)
    })

    it("saves the complete config without dropping untouched fields and offers apply task progress", async () => {
        mocks.updateMutateAsync.mockResolvedValueOnce({config: mocks.config, entityId: "alloy-99", action: "apply_alloy"})
        renderForm()

        fireEvent.click(screen.getByRole("radio", {name: "External URL"}))
        fireEvent.change(screen.getByPlaceholderText("https://grafana.example.com"), {target: {value: "https://saved-grafana.example.com"}})
        fireEvent.click(switchByLabel("Scrape newly created and unlisted containers by default"))
        fireEvent.click(screen.getByRole("button", {name: "Save settings"}))

        await waitFor(() => expect(mocks.updateMutateAsync).toHaveBeenCalledTimes(1))
        const sentConfig = mocks.updateMutateAsync.mock.calls[0][0].config as ObservabilityConfig
        expect(sentConfig.grafanaLink).toMatchObject({source: "external", externalUrl: "https://saved-grafana.example.com"})
        expect(sentConfig.metricsLink).toEqual({source: "instance", serviceName: "vm_main", externalUrl: "", browserUrl: ""})
        expect(sentConfig.tracesLink).toMatchObject({source: "external", externalUrl: "https://tempo.example.com"})
        expect(sentConfig.logsTemplates?.defaultUrl).toBe("/explore?left=loki")
        expect(sentConfig.metricsTemplates?.typeOverrides).toEqual({"service-pgaas": "/d/pg?var-service={{service}}"})
        expect(sentConfig.logScrape).toEqual({scrapeByDefault: false, allow: ["allow_svc"], deny: ["deny_svc"]})

        const watchButton = await screen.findByRole("button", {name: "Watch apply task"})
        fireEvent.click(watchButton)
        expect(screen.getByTestId("task-progress")).toBeTruthy()
    })

    it("shows inline error and toast when Save fails", async () => {
        mocks.updateMutateAsync.mockRejectedValueOnce(new Error("permission denied"))
        renderForm()

        fireEvent.click(screen.getByRole("button", {name: "Save settings"}))
        const alert = await screen.findByRole("alert")
        expect(alert.textContent).toContain("permission denied")
        expect(useToaster.getState().toasts.some((t) => t.description.includes("permission denied"))).toBe(true)
    })

    it("blocks invalid deploy name and starts valid deploy stack with task progress", async () => {
        renderForm()
        const nameInput = screen.getByPlaceholderText("grafana")
        fireEvent.change(nameInput, {target: {value: "BAD NAME"}})
        fireEvent.click(screen.getByRole("button", {name: "Deploy stack"}))
        expect(screen.getByText(/Instance name must be/)).toBeTruthy()
        expect(screen.queryByTestId("task-progress")).toBeNull()

        fireEvent.change(nameInput, {target: {value: "grafana-stack"}})
        fireEvent.click(screen.getByRole("button", {name: "Deploy stack"}))
        const progress = screen.getByTestId("task-progress")
        expect(progress.getAttribute("data-meta")).toBe("grafana-stack")

        fireEvent.click(screen.getByRole("button", {name: "run-stub"}))
        await waitFor(() => expect(mocks.deployMutateAsync).toHaveBeenCalledWith({
            name: "grafana-stack",
            includeLoki: true,
            includeVictoriaMetrics: true,
            includeTempo: true,
            includeAlloy: true,
        }))
    })
})
