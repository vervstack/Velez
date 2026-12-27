import {Link} from "react-router-dom"

import cls from "@/pages/container-registry/components/RegistryInstanceRow/RegistryInstanceRow.module.css"
import {Routes} from "@/app/router/Routes.ts"
import type {RegistryInstance} from "@/app/api/velez"
import StatusDot from "@/components/base/StatusDot.tsx"
import Button from "@/components/base/Button.tsx"
import {getLinkToPort} from "@/model/services/VervPlugins.tsx"
import {
    mapRegistryInstanceStatus,
    formatRegistryInstanceCreatedAt,
    formatRegistryInstanceStorage,
} from "@/processes/mappings/registry_instances.ts"

interface Props {
    instance: RegistryInstance
}

export default function RegistryInstanceRow({instance}: Props) {
    const name = instance.name ?? ""
    const displayName = instance.displayName || name
    const status = mapRegistryInstanceStatus(instance.status)
    const isRunning = status === "running"
    const hasImageBrowser = !!instance.uiPort && instance.uiPort !== 0 && isRunning

    function handleOpenImageBrowser() {
        window.open(getLinkToPort(instance.uiPort as number), "_blank")
    }

    return (
        <div className={cls.RegistryInstanceRowContainer}>
            <div className={cls.row}>
                <StatusDot status={status} pulse/>
                <Link className={cls.name} to={Routes.Service + "/" + name}>{displayName}</Link>
                <span className={cls.cell}>{formatRegistryInstanceStorage(instance)}</span>
                <span className={cls.cell}>{formatRegistryInstanceCreatedAt(instance.createdAt)}</span>
                <div className={cls.actions}>
                    {hasImageBrowser && (
                        <Button sm onClick={handleOpenImageBrowser}>
                            Open image browser ↗
                        </Button>
                    )}
                </div>
            </div>
        </div>
    )
}
