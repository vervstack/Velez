import {Link} from "react-router-dom"

import type {WebServer} from "@/app/api/velez/webserver_api.pb"
import {Routes} from "@/app/router/Routes.ts"
import type {DotStatus} from "@/components/base/StatusDot.tsx"
import StatusDot from "@/components/base/StatusDot.tsx"
import cls from "@/pages/webservers/components/WebServerInstanceRow/WebServerInstanceRow.module.css"

interface Props {
    instance: WebServer

    onSelect(name: string): void
}

export function mapWebServerStatus(status?: string): DotStatus {
    const value = (status ?? "").toLowerCase()
    if (value.includes("run")) return "running"
    if (value.includes("pend")) return "pending"
    if (value.includes("creat")) return "creating"
    if (value.includes("degrad") || value.includes("restart")) return "degraded"
    return "stopped"
}

export function webServerSource(instance: WebServer): string {
    if (instance.isAdoptionPending) return "Adoption pending"
    if (instance.isAdopted) return "Adopted"
    return "Created"
}

export default function WebServerInstanceRow({instance, onSelect}: Props) {
    const name = instance.name ?? ""

    return (
        <div className={cls.WebServerInstanceRowContainer} onClick={() => onSelect(name)}>
            <StatusDot status={mapWebServerStatus(instance.status)} pulse/>
            <Link className={cls.Name} to={Routes.Service + "/" + name}>{name}</Link>
            <span className={cls.Cell}>{instance.environment || "-"}</span>
            <span className={cls.Cell}>{instance.httpPort || "-"}</span>
            <span className={cls.Cell}>{instance.httpsPort || "-"}</span>
            <span className={cls.Cell}>{webServerSource(instance)}</span>
        </div>
    )
}
