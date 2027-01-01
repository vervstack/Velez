import {render, screen, fireEvent} from "@testing-library/react"
import {afterEach, beforeEach, describe, expect, it, vi} from "vitest"

import ObservabilityTools from "@/widgets/service/ObservabilityTools/ObservabilityTools.tsx"
import Dialog, {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {ObservabilitySignalState} from "@/processes/api/observability.ts"
import type {ObservabilitySignal, ServiceObservability} from "@/processes/api/observability.ts"

const mocks = vi.hoisted(() => ({
    queryResult: {data: undefined, isLoading: false, isError: false} as {
        data?: {observability?: unknown}
        isLoading: boolean
        isError: boolean
    },
}))

vi.mock("@/processes/queries/observability.ts", async (importOriginal) => {
    const original = await importOriginal<Record<string, unknown>>()
    return {
        ...original,
        useServiceObservabilityQuery: () => mocks.queryResult,
    }
})

vi.mock("@/dialogs/LinkObservabilityDialog/LinkObservabilityDialog.tsx", () => ({
    default: ({serviceName}: {serviceName: string}) => (
        <output className="stubLinkDialog" data-testid="link-observability-dialog" data-service={serviceName}/>
    ),
}))

function renderTools(serviceName: string | undefined = "pgaas_main") {
    return render(
        <>
            <ObservabilityTools serviceName={serviceName}/>
            <Dialog/>
        </>,
    )
}

function signal(overrides: Partial<ObservabilitySignal>): ObservabilitySignal {
    return {state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_NOT_LINKED, ...overrides}
}

function setObservability(obs?: ServiceObservability, extra?: {isLoading?: boolean; isError?: boolean}) {
    mocks.queryResult = {
        data: obs ? {observability: obs} : undefined,
        isLoading: Boolean(extra?.isLoading),
        isError: Boolean(extra?.isError),
    }
}

describe("ObservabilityTools", () => {
    beforeEach(() => {
        useDialog.setState({children: null})
        setObservability()
    })

    afterEach(() => {
        useDialog.setState({children: null})
    })

    it("renders unlocked signals as new-tab links to exact backend URLs and keeps Errors/Git disabled", () => {
        setObservability({
            logs: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED, url: "https://g.example.com/explore?left=a%3Cb"}),
            metrics: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED, url: "https://g.example.com/d/dash?var-service=pgaas_main"}),
            traces: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED, url: "/explore?orgId=1"}),
            grafanaBrowserUrl: "https://g.example.com",
        })
        renderTools()

        const cases: [string, string][] = [
            ["Logs", "https://g.example.com/explore?left=a%3Cb"],
            ["Metrics", "https://g.example.com/d/dash?var-service=pgaas_main"],
            ["Traces", "/explore?orgId=1"],
        ]
        for (const [label, href] of cases) {
            const tile = screen.getByText(label).parentElement as HTMLElement
            expect(tile.tagName).toBe("A")
            expect(tile.getAttribute("href")).toBe(href)
            expect(tile.getAttribute("target")).toBe("_blank")
            expect(tile.getAttribute("rel")).toBe("noopener noreferrer")
            expect(tile.getAttribute("aria-disabled")).toBeNull()
            expect(tile.getAttribute("data-tooltip-content")).not.toBe("not available")
        }

        for (const label of ["Errors", "Git"]) {
            const tile = screen.getByText(label).parentElement as HTMLElement
            expect(tile.tagName).toBe("DIV")
            expect(tile.getAttribute("aria-disabled")).toBe("true")
            expect(tile.getAttribute("data-tooltip-content")).toBe("not available")
            expect(tile.getAttribute("data-tooltip-id")).toBe("root-tooltip")
        }
    })

    it("renders signal_disabled tiles with aria-disabled, specific backend tooltip and no link", () => {
        const metricsTip = "VictoriaMetrics is not linked — connect it in Grafana plugin settings"
        const tracesTip = "Set otel_port in .verv deployment config and link Tempo in Grafana plugin settings"
        setObservability({
            logs: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED, url: "https://g.example.com/logs", scrapingEnabled: false}),
            metrics: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED, tooltip: metricsTip, reason: "no_metrics_port"}),
            traces: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED, tooltip: tracesTip}),
            grafanaBrowserUrl: "https://g.example.com",
        })
        renderTools()

        for (const [label, expectedTip] of [["Metrics", metricsTip], ["Traces", tracesTip]] as const) {
            const tile = screen.getByText(label).parentElement as HTMLElement
            expect(tile.tagName).toBe("DIV")
            expect(tile.getAttribute("aria-disabled")).toBe("true")
            expect(tile.getAttribute("data-tooltip-content")).toBe(expectedTip)
            expect(tile.getAttribute("data-tooltip-content")).not.toBe("not available")
        }
        expect(screen.getByText("Metrics").closest("a")).toBeNull()
    })

    it("renders not_linked tooltip with linking hint and opens per-service link dialog from entry button", () => {
        setObservability({
            logs: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_NOT_LINKED}),
            metrics: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_NOT_LINKED}),
            traces: signal({state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_NOT_LINKED}),
        })
        renderTools("my_service")

        const logsTile = screen.getByText("Logs").parentElement as HTMLElement
        expect(logsTile.getAttribute("aria-disabled")).toBe("true")
        expect(logsTile.getAttribute("data-tooltip-content")).toMatch(/Grafana is not linked/i)
        expect(logsTile.getAttribute("data-tooltip-content")).toMatch(/Observability settings/i)

        fireEvent.click(screen.getByRole("button", {name: /Observability settings/}))
        const dialog = screen.getByTestId("link-observability-dialog")
        expect(dialog.getAttribute("data-service")).toBe("my_service")
    })

    it("shows calm scrape dot and summary tooltip on Logs when scrapingEnabled is true", () => {
        setObservability({
            logs: signal({
                state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED,
                url: "https://g.example.com/explore?logs=1",
                scrapingEnabled: true,
                scrapeRuleSummary: "allowlist",
                tooltip: "",
            }),
            grafanaBrowserUrl: "https://g.example.com",
        })
        renderTools()

        expect(screen.getByTestId("logs-scrape-dot")).toBeTruthy()
        const logsTile = screen.getByText("Logs").parentElement as HTMLElement
        const tip = logsTile.getAttribute("data-tooltip-content") ?? ""
        expect(tip).toContain("Log collection enabled")
        expect(tip).toContain("allowlist")
        expect(tip).toContain("Grafana plugin")
    })

    it("uses backend logs tooltip verbatim when present on active scrape", () => {
        const backendTip = "Log collection enabled for this service. Configure in Grafana plugin → Log collection"
        setObservability({
            logs: signal({
                state: ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED,
                url: "https://g.example.com/explore",
                scrapingEnabled: true,
                tooltip: backendTip,
            }),
        })
        renderTools()
        expect(screen.getByTestId("logs-scrape-dot")).toBeTruthy()
        expect((screen.getByText("Logs").parentElement as HTMLElement).getAttribute("data-tooltip-content")).toBe(backendTip)
    })

    it("handles loading, error and missing serviceName without broken links", () => {
        setObservability(undefined, {isLoading: true})
        const {container, unmount} = render(<ObservabilityTools serviceName="svc_loading"/>)
        expect(container.querySelectorAll("a")).toHaveLength(0)
        expect(screen.getByText("Logs").parentElement?.getAttribute("aria-disabled")).toBe("true")
        unmount()

        setObservability(undefined, {isError: true})
        renderTools("svc_error")
        expect((screen.getByText("Logs").parentElement as HTMLElement).getAttribute("data-tooltip-content")).toContain("unavailable")

        render(<ObservabilityTools/>)
        expect(screen.getAllByText("Logs").length).toBeGreaterThan(0)
    })
})
