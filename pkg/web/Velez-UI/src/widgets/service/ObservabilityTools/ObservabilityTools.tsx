import type {ComponentType, ReactElement} from "react"
import cn from "classnames"

import cls from "@/widgets/service/ObservabilityTools/ObservabilityTools.module.css"
import TerminalIcon from "@/components/base/icons/TerminalIcon.tsx"
import BarChartIcon from "@/components/base/icons/BarChartIcon.tsx"
import ActivityIcon from "@/components/base/icons/ActivityIcon.tsx"
import AlertTriangleIcon from "@/components/base/icons/AlertTriangleIcon.tsx"
import GitBranchIcon from "@/components/base/icons/GitBranchIcon.tsx"
import SettingsIcon from "@/components/base/icons/SettingsIcon.tsx"
import StatusDot from "@/components/base/StatusDot.tsx"
import Button from "@/components/base/Button.tsx"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {ObservabilitySignalState} from "@/processes/api/observability.ts"
import type {ObservabilitySignal} from "@/processes/api/observability.ts"
import {useServiceObservabilityQuery} from "@/processes/queries/observability.ts"
import LinkObservabilityDialog from "@/dialogs/LinkObservabilityDialog/LinkObservabilityDialog.tsx"

interface ObservabilityToolsProps {
    serviceName?: string
}

interface SignalTool {
    label: "Logs" | "Metrics" | "Traces"
    signal?: ObservabilitySignal
    Icon: ComponentType<{className?: string}>
}

const UNLOCKED = ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_UNLOCKED
const SIGNAL_DISABLED = ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_SIGNAL_DISABLED

function buildLogsTooltip(logs: ObservabilitySignal): string {
    if (logs.tooltip?.trim()) return logs.tooltip.trim()
    const summary = logs.scrapeRuleSummary?.trim()
    const rulePart = summary ? ` (${summary})` : ""
    return `Log collection enabled${rulePart}. Configure in Grafana plugin → Log collection.`
}

function resolveLockedTooltip(label: string, signal: ObservabilitySignal | undefined): string {
    if (signal?.tooltip?.trim()) return signal.tooltip.trim()
    if (signal?.reason?.trim()) return signal.reason.trim()
    if (signal?.state === ObservabilitySignalState.OBSERVABILITY_SIGNAL_STATE_NOT_LINKED) {
        return "Grafana is not linked — link a Velez Grafana or external URL in Observability settings below, " +
            "or in Control Plane → Grafana plugin settings"
    }
    if (signal?.state === SIGNAL_DISABLED) {
        return `${label} is disabled for this service — enable it in Observability settings below or Grafana plugin settings`
    }
    return "Grafana is not linked — link observability in Observability settings below or Grafana plugin settings"
}

function resolveSignalTooltip(tool: SignalTool, isLoading: boolean, isError: boolean): string {
    const {label, signal} = tool
    const unlocked = signal?.state === UNLOCKED && Boolean(signal?.url)
    const scrapingActive = label === "Logs" && Boolean(signal?.scrapingEnabled)
    if (unlocked && signal) {
        return label === "Logs" && signal.scrapingEnabled
            ? buildLogsTooltip(signal)
            : (signal.tooltip?.trim() || "Open in Grafana")
    }
    if (isLoading && !signal) return "Loading observability status…"
    if (isError && !signal) {
        return "Observability status is unavailable — open Observability settings below to check configuration"
    }
    if (scrapingActive && signal) return buildLogsTooltip(signal)
    return resolveLockedTooltip(label, signal)
}

function renderSignalTile(tool: SignalTool, isLoading: boolean, isError: boolean): ReactElement {
    const {label, signal, Icon} = tool
    const unlocked = signal?.state === UNLOCKED && Boolean(signal.url)
    const scrapingActive = label === "Logs" && Boolean(signal?.scrapingEnabled)
    const tooltip = resolveSignalTooltip(tool, isLoading, isError)

    const badge = scrapingActive ? (
        <span className={cls.ScrapeDot} data-testid="logs-scrape-dot" aria-label="Log collection enabled">
            <StatusDot status="enabled" pulse={false}/>
        </span>
    ) : null

    const content = (
        <>
            <span className={cls.ToolIcon}><Icon/></span>
            <span className={cls.ToolLabel}>{label}</span>
            {badge}
        </>
    )

    if (unlocked && signal?.url) {
        return (
            <a
                key={label}
                href={signal.url}
                target="_blank"
                rel="noopener noreferrer"
                className={cn(cls.ToolCard, cls.ToolCardUnlocked)}
                data-tooltip-id="root-tooltip"
                data-tooltip-content={tooltip}
            >
                {content}
            </a>
        )
    }

    return (
        <div
            key={label}
            className={cls.ToolCard}
            aria-disabled="true"
            data-tooltip-id="root-tooltip"
            data-tooltip-content={tooltip}
        >
            {content}
        </div>
    )
}

export default function ObservabilityTools({serviceName}: ObservabilityToolsProps) {
    const obsQuery = useServiceObservabilityQuery(serviceName, Boolean(serviceName))
    const {OpenDialog} = useDialog()
    const obs = obsQuery.data?.observability

    function handleOpenSettings() {
        if (!serviceName) return
        OpenDialog(<LinkObservabilityDialog serviceName={serviceName}/>)
    }

    const signalTools: SignalTool[] = [
        {label: "Logs", signal: obs?.logs, Icon: TerminalIcon},
        {label: "Metrics", signal: obs?.metrics, Icon: BarChartIcon},
        {label: "Traces", signal: obs?.traces, Icon: ActivityIcon},
    ]
    const placeholderTools = [
        {label: "Errors", Icon: AlertTriangleIcon},
        {label: "Git", Icon: GitBranchIcon},
    ]

    return (
        <div className={cls.ObservabilityToolsWrapper}>
            <div className={cls.ObservabilityToolsContainer} aria-busy={obsQuery.isLoading ? true : undefined}>
                {signalTools.map((tool) => renderSignalTile(tool, obsQuery.isLoading, obsQuery.isError))}
                {placeholderTools.map(({label, Icon}) => (
                    <div
                        key={label}
                        className={cls.ToolCard}
                        aria-disabled="true"
                        data-tooltip-id="root-tooltip"
                        data-tooltip-content="not available"
                    >
                        <span className={cls.ToolIcon}><Icon/></span>
                        <span className={cls.ToolLabel}>{label}</span>
                    </div>
                ))}
            </div>
            <div className={cls.SettingsRow}>
                <Button
                    variant="ghost"
                    size="action"
                    leftIcon={<SettingsIcon/>}
                    onClick={handleOpenSettings}
                    disabled={!serviceName}
                    tooltipContent="Link Grafana for this service or adjust metrics and log scraping"
                    className={cls.SettingsButton}
                >
                    Observability settings
                </Button>
            </div>
        </div>
    )
}
