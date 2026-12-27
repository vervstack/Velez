import {Link} from "react-router-dom"

import cls from "@/pages/postgres/components/PgInstanceRow/PgInstanceRow.module.css"
import {Routes} from "@/app/router/Routes.ts"
import type {PgInstance} from "@/app/api/velez"
import StatusDot from "@/components/base/StatusDot.tsx"
import {mapPgInstanceStatus, formatPgInstanceCreatedAt} from "@/processes/mappings/pg_instances.ts"

interface Props {
    instance: PgInstance
}

export default function PgInstanceRow({instance}: Props) {
    const name = instance.name ?? ""
    const displayName = instance.displayName || name

    return (
        <div className={cls.PgInstanceRowContainer}>
            <div className={cls.row}>
                <StatusDot status={mapPgInstanceStatus(instance.status)} pulse/>
                <Link className={cls.name} to={Routes.Service + "/" + name}>{displayName}</Link>
                <span className={cls.cell}>{instance.dbName}</span>
                <span className={cls.cell}>{formatPgInstanceCreatedAt(instance.createdAt)}</span>
            </div>
        </div>
    )
}
