import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import {GetServiceByNameQuery} from "@/processes/queries/services.ts"
import GrafanaConnectionBody from "@/widgets/service/ObservabilityConnectionSection/GrafanaConnectionBody.tsx"
import LokiConnectionBody from "@/widgets/service/ObservabilityConnectionSection/LokiConnectionBody.tsx"
import VictoriaMetricsConnectionBody
    from "@/widgets/service/ObservabilityConnectionSection/VictoriaMetricsConnectionBody.tsx"
import TempoConnectionBody from "@/widgets/service/ObservabilityConnectionSection/TempoConnectionBody.tsx"

type ObservabilityEngine = "grafana" | "loki" | "victoriametrics" | "tempo"

function observabilityEngineOf(labels?: string[]): ObservabilityEngine | undefined {
    if (labels?.includes("service-grafana")) return "grafana"
    if (labels?.includes("service-loki")) return "loki"
    if (labels?.includes("service-victoriametrics")) return "victoriametrics"
    if (labels?.includes("service-tempo")) return "tempo"
    return undefined
}

interface Props {
    serviceName: string
}

export default function ObservabilityConnectionSection({serviceName}: Props) {
    const serviceQuery = GetServiceByNameQuery(serviceName)
    const engine = observabilityEngineOf(serviceQuery.data?.labels)
    if (!engine) return null

    return (
        <section className={cls.Container} aria-label="Connection">
            <h2 className={cls.SectionTitle}>Connection</h2>
            {engine === "grafana" && <GrafanaConnectionBody serviceName={serviceName}/>}
            {engine === "loki" && <LokiConnectionBody serviceName={serviceName}/>}
            {engine === "victoriametrics" && <VictoriaMetricsConnectionBody serviceName={serviceName}/>}
            {engine === "tempo" && <TempoConnectionBody serviceName={serviceName}/>}
        </section>
    )
}
