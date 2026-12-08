import {Link} from "react-router-dom"
import {Routes} from "@/app/router/Routes.ts"

import cls from "@/pages/dinds/components/DindRow/DindRow.module.css"
import type {DindInfo} from "@/app/api/velez/dind_api.pb"

interface Props {
    dind: DindInfo
}

export default function DindRow({dind}: Props) {

    const name = dind.name ?? ""

    return (
        <div className={cls.DindRowContainer}>
            <div className={cls.Row}>
                <Link className={cls.Name} to={`${Routes.Service}/${encodeURIComponent(name)}`}>{name}</Link>
                <span className={cls.Cell}>{dind.address || "-"}</span>
                <span className={cls.Cell}>{dind.isSysboxEnabled ? "Yes" : "No"}</span>
                <span className={cls.Cell}>
                    {dind.createdAt ? new Date(dind.createdAt as never).toLocaleDateString() : "-"}
                </span>
                <div className={cls.Actions}/>
            </div>
        </div>
    )
}
