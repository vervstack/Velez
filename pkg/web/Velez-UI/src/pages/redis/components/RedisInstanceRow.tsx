import {Link} from "react-router-dom"

import type {RedisInstance} from "@/app/api/velez/redis_api.pb"
import cls from "@/pages/redis/components/RedisInstanceRow.module.css"
import {Routes} from "@/app/router/Routes.ts"

interface Props {
    item: RedisInstance
}

function portSummary(item: RedisInstance): string {
    const port = item.port ?? 6379
    if (item.exposedPort) return `${item.role || "master"} · ${item.group || "—"} · ${port} → ${item.exposedPort}`
    return `${item.role || "master"} · ${item.group || "—"} · ${port} (internal)`
}

export default function RedisInstanceRow({item}: Props) {
    const serviceName = item.name ?? ""
    const bareName = item.displayName || serviceName.replace(/^redis_/, "")

    return (
        <div className={cls.RedisInstanceRowContainer}>
            <Link to={`${Routes.Service}/${serviceName}`}>{bareName}</Link>
            <span>{item.environment || "—"}</span>
            <span className={cls.Summary}>{portSummary(item)}</span>
            <span>{item.createdAt ? new Date(item.createdAt).toLocaleDateString() : "-"}</span>
        </div>
    )
}
