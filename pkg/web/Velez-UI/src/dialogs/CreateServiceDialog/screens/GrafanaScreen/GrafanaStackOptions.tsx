import {Checkbox} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/GrafanaScreen/GrafanaScreen.module.css"

interface Props {
    includeLoki: boolean
    includeVictoriaMetrics: boolean
    includeTempo: boolean
    includeAlloy: boolean
    onLokiChange(isChecked: boolean): void
    onVictoriaMetricsChange(isChecked: boolean): void
    onTempoChange(isChecked: boolean): void
    onAlloyChange(isChecked: boolean): void
}

export default function GrafanaStackOptions(props: Props) {
    return (
        <div className={cls.StackOptions} role="group" aria-label="Observability stack">
            <span className={cls.GroupLabel}>Observability stack</span>
            <div className={cls.StackOption}>
                <Checkbox label="Loki" checked={props.includeLoki} onChange={props.onLokiChange}/>
                <p className={cls.OptionHint}>Logs backend — stores logs for linked services.</p>
            </div>
            <div className={cls.StackOption}>
                <Checkbox
                    label="VictoriaMetrics"
                    checked={props.includeVictoriaMetrics}
                    onChange={props.onVictoriaMetricsChange}
                />
                <p className={cls.OptionHint}>Metrics backend — stores metrics and powers dashboards.</p>
            </div>
            <div className={cls.StackOption}>
                <Checkbox label="Tempo" checked={props.includeTempo} onChange={props.onTempoChange}/>
                <p className={cls.OptionHint}>Traces backend — stores distributed traces.</p>
            </div>
            <div className={cls.StackOption}>
                <Checkbox label="Alloy collector" checked={props.includeAlloy} onChange={props.onAlloyChange}/>
                <p className={cls.OptionHint}>
                    Collects container logs, metrics and traces for linked backends.
                    Controlled by Grafana plugin settings.
                </p>
            </div>
        </div>
    )
}
