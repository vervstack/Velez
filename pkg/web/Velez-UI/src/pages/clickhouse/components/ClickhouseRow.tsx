import {Link} from "react-router-dom"

import cls from "@/pages/clickhouse/ClickhouseRow.module.css"
import {Routes} from "@/app/router/Routes.ts"
import type {ClickhouseInstance} from "@/app/api/velez/clickhouse_api.pb"
import {clickhouseBareName, clickhouseShardSummary} from "@/processes/mappings/clickhouse.ts"

interface Props {
    item: ClickhouseInstance
}

export default function ClickhouseRow({item}: Props) {
    const fullName = item.name ?? ""
    const displayName = item.displayName || clickhouseBareName(fullName)
    const httpSummary = item.exposedPort ? `8123 → ${item.exposedPort}` : "8123 (internal)"
    const created = item.createdAt ? new Date(item.createdAt).toLocaleDateString() : "-"

    return (
        <div className={cls.ClickhouseRow}>
            <Link to={`${Routes.Service}/${encodeURIComponent(fullName)}`}>{displayName}</Link>
            <span>{clickhouseShardSummary(item)}</span>
            <span>{`${item.adminUsername || "default"} · ${httpSummary}`}</span>
            <span>{item.environment || "-"}</span>
            <span>{created}</span>
        </div>
    )
}
