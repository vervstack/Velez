import {useNavigate} from "react-router-dom"
import {ConfirmDialog} from "@vervstack/chures"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {Routes} from "@/app/router/Routes.ts"
import {aasRouteForLabels} from "@/processes/mappings/aasRoutes.ts"
import {useDropGrafanaInstanceMutation} from "@/processes/queries/grafana_aas.ts"
import {useDropLokiInstanceMutation} from "@/processes/queries/loki_aas.ts"
import {useDropVictoriaMetricsInstanceMutation} from "@/processes/queries/victoria_metrics_aas.ts"
import {useDropTempoInstanceMutation} from "@/processes/queries/tempo_aas.ts"

export type ObservabilityDropEngine = "grafana" | "loki" | "victoriaMetrics" | "tempo"

export function observabilityDropEngineForLabels(labels?: string[]): ObservabilityDropEngine | undefined {
    if (labels?.includes("service-grafana")) return "grafana"
    if (labels?.includes("service-loki")) return "loki"
    if (labels?.includes("service-victoriametrics")) return "victoriaMetrics"
    if (labels?.includes("service-tempo")) return "tempo"
    return undefined
}

const ENGINE_LABELS: Record<ObservabilityDropEngine, string> = {
    grafana: "Grafana",
    loki: "Loki",
    victoriaMetrics: "VictoriaMetrics",
    tempo: "Tempo",
}

const SERVICE_LABELS: Record<ObservabilityDropEngine, string> = {
    grafana: "service-grafana",
    loki: "service-loki",
    victoriaMetrics: "service-victoriametrics",
    tempo: "service-tempo",
}

const FALLBACK_ROUTES: Record<ObservabilityDropEngine, Routes> = {
    grafana: Routes.Grafana,
    loki: Routes.Loki,
    victoriaMetrics: Routes.VictoriaMetrics,
    tempo: Routes.Tempo,
}

interface Props {
    engine: ObservabilityDropEngine
    name: string
    serviceName: string
}

export default function ObservabilityDropDialog({engine, name, serviceName}: Props) {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const navigate = useNavigate()

    const dropGrafana = useDropGrafanaInstanceMutation()
    const dropLoki = useDropLokiInstanceMutation()
    const dropVictoriaMetrics = useDropVictoriaMetricsInstanceMutation()
    const dropTempo = useDropTempoInstanceMutation()

    const dropMutation = engine === "grafana" ? dropGrafana
        : engine === "loki" ? dropLoki
            : engine === "victoriaMetrics" ? dropVictoriaMetrics : dropTempo

    const message = `${ENGINE_LABELS[engine]} instance ${name} will be removed and its data volume permanently deleted. ` +
        "This action cannot be undone."

    function handleConfirm() {
        return dropMutation.mutateAsync(serviceName)
            .then(() => {
                CloseDialog()
                const target = aasRouteForLabels([SERVICE_LABELS[engine]]) ?? FALLBACK_ROUTES[engine]
                navigate(target)
            })
            .catch(toaster.catchGrpc)
    }

    return (
        <ConfirmDialog
            danger
            title={`Drop ${ENGINE_LABELS[engine]} instance?`}
            message={message}
            confirmLabel="Drop"
            onConfirm={handleConfirm}
            onClose={CloseDialog}
        />
    )
}
