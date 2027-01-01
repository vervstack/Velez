import {Link} from "react-router-dom"

import type {VictoriaMetricsInstance} from "@/app/api/velez/victoria_metrics_api.pb"
import cls from "@/pages/victoria-metrics/components/VictoriaMetricsInstanceRow.module.css"
import {Routes} from "@/app/router/Routes.ts"
import {wireTimestampToMillis, type WireTimestamp} from "@/processes/mappings/wireTimestamp.ts"

interface Props {
    item: VictoriaMetricsInstance
}

export default function VictoriaMetricsInstanceRow({item}: Props) {
    const serviceKey = item.serviceName || item.name || ""
    const bareName = item.displayName || serviceKey.replace(/^victoriametrics_/, "")
    const createdMillis = wireTimestampToMillis(item.createdAt as WireTimestamp | undefined)

    return (
        <div className={cls.Row}>
            <Link className={cls.NameLink} to={`${Routes.Service}/${serviceKey}`}>{bareName || serviceKey}</Link>
            <span className={cls.Status}>{item.status || "—"}</span>
            <span>{createdMillis ? new Date(createdMillis).toLocaleDateString() : "—"}</span>
        </div>
    )
}
