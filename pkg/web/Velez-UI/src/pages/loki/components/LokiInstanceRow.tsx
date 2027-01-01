import {Link} from "react-router-dom"

import type {LokiInstance} from "@/app/api/velez/loki_api.pb"
import cls from "@/pages/loki/components/LokiInstanceRow.module.css"
import {Routes} from "@/app/router/Routes.ts"
import {wireTimestampToMillis, type WireTimestamp} from "@/processes/mappings/wireTimestamp.ts"

interface Props {
    item: LokiInstance
}

export default function LokiInstanceRow({item}: Props) {
    const serviceKey = item.serviceName || item.name || ""
    const bareName = item.displayName || serviceKey.replace(/^loki_/, "")
    const createdMillis = wireTimestampToMillis(item.createdAt as WireTimestamp | undefined)

    return (
        <div className={cls.Row}>
            <Link className={cls.NameLink} to={`${Routes.Service}/${serviceKey}`}>{bareName || serviceKey}</Link>
            <span className={cls.Status}>{item.status || "—"}</span>
            <span>{createdMillis ? new Date(createdMillis).toLocaleDateString() : "—"}</span>
        </div>
    )
}
