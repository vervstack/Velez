import type {ReactNode} from "react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import LinkObservabilityDialog from "@/dialogs/LinkObservabilityDialog/LinkObservabilityDialog.tsx"
import {observabilityService, ObservabilitySignalState} from "@/processes/api/observability.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"

const originalCloseDialog = useDialog.getState().CloseDialog

function renderDialog(serviceName = "pgaas_main") {
    const client = new QueryClient({defaultOptions: {queries: {retry: false}, mutations: {retry: false}}})
    function wrapper({children}: {children: ReactNode}) {
        return <QueryClientProvider client={client}>{children}</QueryClientProvider>
    }
    return render(<LinkObservabilityDialog serviceName={serviceName}/>, {wrapper})
}

function switchByLabel(label: string): HTMLElement {
    const labelEl = screen.getByText(label)
    const toggleButton = labelEl.parentElement?.querySelector('button[role="switch"]')
    if (!toggleButton) throw new Error(`Switch not found for ${label}`)
    return toggleButton as HTMLElement
}

describe("LinkObservabilityDialog", () => {
    beforeEach(() => {
        vi.restoreAllMocks()
        useToaster.setState({toasts: []})
        vi.spyOn(observabilityService, "getConfig").mockResolvedValue({
            config: {
                grafanaLink: {source: "external", externalUrl: "https://plugin-grafana.example.com"},
                metricsTemplates: {defaultUrl: "/d/m", typeOverrides: {}},
            },
        })
        vi.spyOn(observabilityService, "getServiceObservability").mockResolvedValue({
            observability: {
                logs: {state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED, scrapingEnabled: true},
                metricsPort: 9100,
            },
        })
        vi.spyOn(observabilityService, "listGrafanaInstances").mockResolvedValue({
            instances: [{serviceName: "grafana_main", name: "grafana_main", displayName: "Main Grafana"}],
            total: 1,
        })
    })

    afterEach(() => {
        useDialog.setState({children: null, CloseDialog: originalCloseDialog})
        vi.restoreAllMocks()
    })

    it("sends clearGrafanaOverride when using plugin default and leaves untouched toggles out", async () => {
        const updateSpy = vi.spyOn(observabilityService, "updateServiceObservability").mockResolvedValue({})
        const closeSpy = vi.fn()
        useDialog.setState({CloseDialog: closeSpy})

        renderDialog("pgaas_main")
        const saveButton = await screen.findByRole("button", {name: "Save"})
        await waitFor(() => expect((saveButton as HTMLButtonElement).disabled).toBe(false))

        fireEvent.click(saveButton)
        await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1))
        expect(updateSpy.mock.calls[0][0]).toEqual({serviceKey: "pgaas_main", clearGrafanaOverride: true})
        await waitFor(() => expect(closeSpy).toHaveBeenCalledTimes(1))
    })

    it("links an external Grafana URL with Ping and log scrape toggle off", async () => {
        const updateSpy = vi.spyOn(observabilityService, "updateServiceObservability").mockResolvedValue({})
        const pingSpy = vi.spyOn(observabilityService, "pingTarget").mockResolvedValue({ok: true, message: "HTTP 200"})
        renderDialog("svc_external")

        await screen.findByDisplayValue("9100")
        fireEvent.click(screen.getByRole("button", {name: "Use plugin default"}))
        fireEvent.mouseDown(screen.getByText("External Grafana URL"))

        const urlInput = screen.getByPlaceholderText("https://grafana.example.com")
        fireEvent.change(urlInput, {target: {value: "https://external-grafana.example.com"}})
        fireEvent.click(screen.getByRole("button", {name: "Ping"}))
        await screen.findByText(/Reachable/)
        expect(pingSpy).toHaveBeenCalledWith({url: "https://external-grafana.example.com", kind: "grafana"})

        fireEvent.click(switchByLabel("Scrape logs for this service"))
        fireEvent.click(screen.getByRole("button", {name: "Save"}))

        await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1))
        expect(updateSpy.mock.calls[0][0]).toMatchObject({
            serviceKey: "svc_external",
            clearGrafanaOverride: false,
            grafanaLink: {
                source: "external",
                externalUrl: "https://external-grafana.example.com",
                serviceName: "",
            },
            logScrapeEnabled: false,
        })
    })

    it("links a Velez Grafana instance selected in dropdown", async () => {
        const updateSpy = vi.spyOn(observabilityService, "updateServiceObservability").mockResolvedValue({})
        renderDialog("svc_instance")

        await screen.findByDisplayValue("9100")
        fireEvent.click(screen.getByRole("button", {name: "Use plugin default"}))
        fireEvent.mouseDown(screen.getByText("Link Grafana deployed in Velez"))

        const labelEl = await screen.findByText("Grafana instance")
        const triggerButton = labelEl.parentElement?.querySelector('button[aria-haspopup="listbox"]') as HTMLElement
        fireEvent.click(triggerButton)
        fireEvent.mouseDown(await screen.findByText("Main Grafana (grafana_main)"))

        fireEvent.click(screen.getByRole("button", {name: "Save"}))
        await waitFor(() => expect(updateSpy).toHaveBeenCalledTimes(1))
        expect(updateSpy.mock.calls[0][0].grafanaLink).toMatchObject({
            source: "instance",
            serviceName: "grafana_main",
        })
    })

    it("shows inline error on failed save without closing dialog", async () => {
        vi.spyOn(observabilityService, "updateServiceObservability").mockRejectedValue(new Error("backend rejected update"))
        const closeSpy = vi.fn()
        useDialog.setState({CloseDialog: closeSpy})
        renderDialog("svc_err")

        const saveButton = await screen.findByRole("button", {name: "Save"})
        await waitFor(() => expect((saveButton as HTMLButtonElement).disabled).toBe(false))
        fireEvent.click(saveButton)

        const alert = await screen.findByRole("alert")
        expect(alert.textContent).toContain("backend rejected update")
        expect(closeSpy).not.toHaveBeenCalled()
    })
})
