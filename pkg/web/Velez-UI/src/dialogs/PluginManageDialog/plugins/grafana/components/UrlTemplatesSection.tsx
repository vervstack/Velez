import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import type {GrafanaFormDraft} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import {validateUrlTemplate} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import TemplateOverridesTable from "@/dialogs/PluginManageDialog/plugins/grafana/components/TemplateOverridesTable.tsx"
import Input from "@/components/base/Input.tsx"

interface Props {
    draft: GrafanaFormDraft
    onPatch: (patch: Partial<GrafanaFormDraft>) => void
}

export default function UrlTemplatesSection({draft, onPatch}: Props) {
    function handleMetricsDefaultChange(value: string) {
        onPatch({metricsDefaultUrl: value})
    }

    function handleLogsDefaultChange(value: string) {
        onPatch({logsDefaultUrl: value})
    }

    function handleTracesDefaultChange(value: string) {
        onPatch({tracesDefaultUrl: value})
    }

    function handleMetricsOverridesChange(metricsOverrides: Record<string, string>) {
        onPatch({metricsOverrides})
    }

    function handleLogsOverridesChange(logsOverrides: Record<string, string>) {
        onPatch({logsOverrides})
    }

    function handleTracesOverridesChange(tracesOverrides: Record<string, string>) {
        onPatch({tracesOverrides})
    }

    return (
        <section className={cls.Section}>
            <div className={cls.SectionHeader}>
                <h3 className={cls.SectionTitle}>Dashboard &amp; drilldown links</h3>
            </div>
            <p className={cls.HintText}>
                Use <code>{"{{service}}"}</code> for the exact service name (<code>{"{{service_type}}"}</code> and{" "}
                <code>{"{{container}}"}</code> are also supported). Relative paths starting with <code>/</code> open
                on the linked Grafana; full <code>http(s)://</code> URLs are used as-is. Empty default leaves that
                tile locked with an explaining tooltip.
            </p>

            <Input
                label="Default metrics URL template"
                inputValue={draft.metricsDefaultUrl}
                onChange={handleMetricsDefaultChange}
                placeholder="/d/velez-service-overview/velez-service-overview?var-service={{service}}"
                error={validateUrlTemplate(draft.metricsDefaultUrl, true)}
            />
            <TemplateOverridesTable
                title="Metrics"
                overrides={draft.metricsOverrides}
                onChange={handleMetricsOverridesChange}
            />

            <Input
                label="Logs drilldown URL template"
                inputValue={draft.logsDefaultUrl}
                onChange={handleLogsDefaultChange}
                placeholder="/explore?..."
                error={validateUrlTemplate(draft.logsDefaultUrl, true)}
            />
            <p className={cls.HintText}>
                Any Grafana URL path or full URL works — including Grafana Logs Drilldown
                (<code>/a/grafana-lokiexplore-app/...</code>) and Explore URLs (<code>/explore?...</code>), not only{" "}
                <code>/d/</code> dashboards.
            </p>
            <TemplateOverridesTable
                title="Logs"
                overrides={draft.logsOverrides}
                onChange={handleLogsOverridesChange}
            />

            <Input
                label="Traces default URL template"
                inputValue={draft.tracesDefaultUrl}
                onChange={handleTracesDefaultChange}
                placeholder="/explore?..."
                error={validateUrlTemplate(draft.tracesDefaultUrl, true)}
            />
            <TemplateOverridesTable
                title="Traces"
                overrides={draft.tracesOverrides}
                onChange={handleTracesOverridesChange}
            />
        </section>
    )
}
