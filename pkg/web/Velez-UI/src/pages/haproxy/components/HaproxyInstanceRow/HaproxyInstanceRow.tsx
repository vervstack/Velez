import cn from "classnames"
import {Link} from "react-router-dom"

import type {HaproxyInstance} from "@/app/api/velez/haproxy_api.pb"
import {HaproxyEngine} from "@/processes/api/haproxy.ts"
import {Routes} from "@/app/router/Routes.ts"
import Button from "@/components/base/Button.tsx"
import StatusDot from "@/components/base/StatusDot.tsx"
import cls from "@/pages/haproxy/HaproxyPage.module.css"

// Mirrors labels.HaproxyNamePrefix in internal/domain/labels/verv_labels.go.
const HAPROXY_NAME_PREFIX = "haproxy_"

interface Props {
    instance: HaproxyInstance
    isSelected: boolean
    onSelect(name: string): void
}

export default function HaproxyInstanceRow({instance, isSelected, onSelect}: Props) {
    const name = instance.name ?? ""
    const status = instance.status ?? ""
    const dotStatus = status === "running" ? "running" : status === "restarting" ? "degraded" : "stopped"
    const isCouchdb = instance.engine === HaproxyEngine.HAPROXY_ENGINE_COUCHDB
    const masterLabel = isCouchdb
        ? `CouchDB · ${instance.activeCouchdbBackend || "—"}`
        : (instance.masterPgInstance || "—")

    function handleSelect() {
        onSelect(name)
    }

    return (
        <div className={cn(cls.Row, isSelected && cls.Selected)}>
            <StatusDot status={dotStatus} tooltip={status}/>
            <Link className={cls.Name} to={Routes.Service + "/" + HAPROXY_NAME_PREFIX + name}>{name}</Link>
            <span className={cls.Cell}>{instance.environment || "—"}</span>
            <span className={cls.Cell}>{instance.port || "—"}</span>
            <span className={cls.Cell} title={masterLabel}>{masterLabel}</span>
            <div className={cls.Actions}>
                <Button sm variant={isSelected ? "primary" : "secondary"} onClick={handleSelect}>Manage</Button>
            </div>
        </div>
    )
}
