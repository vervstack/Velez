import {Checkbox, Toggle} from "@vervstack/chures"

import cls from "@/dialogs/LinkObservabilityDialog/LinkObservabilityDialog.module.css"
import Input from "@/components/base/Input.tsx"
import {
    validateMetricsPath,
    validateMetricsPort,
} from "@/dialogs/LinkObservabilityDialog/processes/buildServiceObservabilityRequest.ts"

export interface ServiceMetricsValues {
    metricsEnabled: boolean
    metricsPort: string
    metricsPath: string
    clearMetrics: boolean
    metricsTouched: boolean
}

export interface ServiceMetricsHandlers {
    onEnabledChange: (checked: boolean) => void
    onPortChange: (port: string) => void
    onPathChange: (path: string) => void
    onClearChange: (checked: boolean) => void
}

interface Props {
    values: ServiceMetricsValues
    handlers: ServiceMetricsHandlers
}

export default function ServiceMetricsSection({values, handlers}: Props) {
    const {metricsEnabled, metricsPort, metricsPath, clearMetrics, metricsTouched} = values
    const showFields = metricsEnabled && !clearMetrics
    const showErrors = metricsTouched && !clearMetrics && metricsEnabled

    return (
        <section className={cls.Section}>
            <h3 className={cls.SectionTitle}>Metrics scraping</h3>
            <Toggle label="Metrics port enabled" checked={metricsEnabled} onChange={handlers.onEnabledChange}/>
            {showFields && (
                <>
                    <Input
                        label="Metrics port (optional)"
                        type="number"
                        inputValue={metricsPort}
                        onChange={handlers.onPortChange}
                        placeholder="Auto-detect first exposed port, or e.g. 9100"
                        error={showErrors ? validateMetricsPort(metricsPort) : undefined}
                    />
                    <Input
                        label="Metrics path (optional)"
                        inputValue={metricsPath}
                        onChange={handlers.onPathChange}
                        placeholder="/metrics"
                        error={showErrors ? validateMetricsPath(metricsPath) : undefined}
                    />
                </>
            )}
            <Checkbox
                label="Use .verv default (clear metrics override)"
                checked={clearMetrics}
                onChange={handlers.onClearChange}
            />
            <p className={cls.HintText}>
                Marks a service port for Velez Alloy metrics scraping (leave port blank to use the first exposed TCP port).
                The Metrics tile also unlocks once VictoriaMetrics is linked in Grafana plugin settings.
            </p>
        </section>
    )
}
