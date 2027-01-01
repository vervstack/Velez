import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import ToolLinkFields from "@/dialogs/PluginManageDialog/plugins/grafana/components/ToolLinkFields.tsx"
import BackendLinkCard from "@/dialogs/PluginManageDialog/plugins/grafana/components/BackendLinkCard.tsx"
import type {InstancePickerOption} from "@/dialogs/PluginManageDialog/plugins/grafana/components/ToolLinkFields.tsx"
import type {
    GrafanaFormDraft,
    ToolLinkDraft,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import {
    formatGrafanaLinkStatus,
    validateToolLinkDraft,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import type {ObservabilityToolLink} from "@/processes/api/observability.ts"

export interface BackendInstanceSets {
    grafana: InstancePickerOption[]
    vm: InstancePickerOption[]
    loki: InstancePickerOption[]
    tempo: InstancePickerOption[]
}

export interface BackendLoadingSet {
    grafana: boolean
    vm: boolean
    loki: boolean
    tempo: boolean
}

interface Props {
    draft: GrafanaFormDraft
    onPatch: (patch: Partial<GrafanaFormDraft>) => void
    instances: BackendInstanceSets
    loading: BackendLoadingSet
    savedLink?: ObservabilityToolLink
    showErrors: boolean
}

export default function GrafanaConnectionSection({draft, onPatch, instances, loading, savedLink, showErrors}: Props) {
    function handleGrafanaChange(next: ToolLinkDraft) {
        onPatch({grafana: next})
    }

    function handleVmChange(next: ToolLinkDraft) {
        onPatch({metrics: next})
    }

    function handleLokiChange(next: ToolLinkDraft) {
        onPatch({logs: next})
    }

    function handleTempoChange(next: ToolLinkDraft) {
        onPatch({traces: next})
    }

    return (
        <section className={cls.Section}>
            <div className={cls.SectionHeader}>
                <h3 className={cls.SectionTitle}>Grafana connection</h3>
            </div>
            <div className={cls.LinkStatus}>{formatGrafanaLinkStatus(savedLink)}</div>
            <div className={cls.FieldGroup} data-testid="grafana-link-fields">
                <ToolLinkFields
                    draft={draft.grafana}
                    onChange={handleGrafanaChange}
                    instances={instances.grafana}
                    instancesLoading={loading.grafana}
                    kind="grafana"
                    instanceLabel="Grafana instance"
                    urlPlaceholder="https://grafana.example.com"
                    externalUrlError={showErrors ? validateToolLinkDraft(draft.grafana, "Grafana") : undefined}
                    showBrowserUrl
                />
            </div>

            <div className={cls.FieldGroup}>
                <span className={cls.FieldLabel}>Data backends (used for links and collection)</span>
                <p className={cls.HintText}>
                    Optional VictoriaMetrics (metrics), Loki (logs) and Tempo (traces) targets. Link Velez AAS
                    instances or external URLs independently — leave Not linked to skip.
                </p>
            </div>

            <div className={cls.BackendList}>
                <BackendLinkCard
                    title="Metrics (VictoriaMetrics)"
                    draft={draft.metrics}
                    onChange={handleVmChange}
                    instances={instances.vm}
                    instancesLoading={loading.vm}
                    kind="victoriametrics"
                    instanceLabel="VictoriaMetrics instance"
                    urlPlaceholder="https://vm.example.com"
                />
                <BackendLinkCard
                    title="Logs (Loki)"
                    draft={draft.logs}
                    onChange={handleLokiChange}
                    instances={instances.loki}
                    instancesLoading={loading.loki}
                    kind="loki"
                    instanceLabel="Loki instance"
                    urlPlaceholder="https://loki.example.com"
                />
                <BackendLinkCard
                    title="Traces (Tempo)"
                    draft={draft.traces}
                    onChange={handleTempoChange}
                    instances={instances.tempo}
                    instancesLoading={loading.tempo}
                    kind="tempo"
                    instanceLabel="Tempo instance"
                    urlPlaceholder="https://tempo.example.com"
                />
            </div>
        </section>
    )
}
