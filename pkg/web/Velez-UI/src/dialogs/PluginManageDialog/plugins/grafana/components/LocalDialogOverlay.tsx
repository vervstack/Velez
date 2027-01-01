import type {MouseEvent, ReactNode} from "react"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"

interface Props {
    children: ReactNode
    onClose?: () => void
}

export default function LocalDialogOverlay({children, onClose}: Props) {
    function handleBackdropMouseDown(event: MouseEvent<HTMLDivElement>) {
        if (onClose && event.target === event.currentTarget) onClose()
    }

    return (
        <div className={cls.LocalOverlay} onMouseDown={handleBackdropMouseDown}>
            <div className={cls.LocalDialogCard}>{children}</div>
        </div>
    )
}
