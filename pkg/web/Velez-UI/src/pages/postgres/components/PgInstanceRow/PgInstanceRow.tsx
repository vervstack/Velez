import {useState} from "react"
import {Link} from "react-router-dom"

import cls from "@/pages/postgres/components/PgInstanceRow/PgInstanceRow.module.css"
import {Routes} from "@/app/router/Routes.ts"
import type {PgInstance} from "@/app/api/velez"
import StatusDot from "@/components/base/StatusDot.tsx"
import Button from "@/components/base/Button.tsx"
import {formatPortMapping} from "@/processes/mappings/ports.ts"
import {mapPgInstanceStatus, formatPgInstanceCreatedAt} from "@/processes/mappings/pg_instances.ts"
import PgInstanceCredentials from "@/widgets/PgInstanceCredentials/PgInstanceCredentials.tsx"

interface Props {
    instance: PgInstance
}

export default function PgInstanceRow({instance}: Props) {
    const [expanded, setExpanded] = useState(false)

    const name = instance.name ?? ""
    const displayName = instance.displayName || name

    function handleToggleExpand() {
        setExpanded(!expanded)
    }

    return (
        <div className={cls.PgInstanceRowContainer}>
            <div className={cls.row}>
                <StatusDot status={mapPgInstanceStatus(instance.status)} pulse/>
                <Link className={cls.name} to={Routes.Service + "/" + name}>{displayName}</Link>
                <span className={cls.cell}>{instance.environment || "-"}</span>
                <span className={cls.cell}>{instance.dbName}</span>
                <span className={cls.cell}>{instance.username}</span>
                <span className={cls.cell}>{formatPortMapping(instance.port, instance.exposedPort)}</span>
                <span className={cls.cell}>{formatPgInstanceCreatedAt(instance.createdAt)}</span>
                <div className={cls.actions}>
                    <Button sm onClick={handleToggleExpand}>
                        {expanded ? "Hide" : "Credentials"}
                    </Button>
                </div>
            </div>
            {expanded && (
                <div className={cls.credentials}>
                    <PgInstanceCredentials
                        name={name}
                        dbName={instance.dbName ?? ""}
                        username={instance.username ?? ""}
                    />
                </div>
            )}
        </div>
    )
}
