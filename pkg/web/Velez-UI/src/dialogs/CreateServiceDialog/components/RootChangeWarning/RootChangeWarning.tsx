import cn from "classnames"

import cls from "@/dialogs/CreateServiceDialog/components/RootChangeWarning/RootChangeWarning.module.css"
import {IsStatefullModeEnabled} from "@/processes/queries/control_plane.ts"
import {rootSwitchMessage} from "@/dialogs/CreateServiceDialog/processes/rootSwitchMessage.ts"

interface Props {
    isVisible: boolean
    oldRootName: string
    newRootName: string
    isTailscaleSidecar?: boolean
}

export default function RootChangeWarning({isVisible, oldRootName, newRootName, isTailscaleSidecar = false}: Props) {
    const isClusterMode = IsStatefullModeEnabled()
    const message = rootSwitchMessage({oldRootName, newRootName, isClusterMode})

    return (
        <div
            role="status"
            aria-hidden={!isVisible}
            className={cn(cls.RootChangeWarningContainer, isVisible && cls.Visible)}
        >
            <div className={cls.Inner}>
                <strong className={cls.Lead}>Network root changes</strong>
                <span className={cls.Message}>{message}</span>
            </div>
            {isVisible && isTailscaleSidecar && (
                <div className={cls.Inner}>
                    <strong className={cls.Lead}>Tailscale root switch</strong>
                    <span className={cls.Message}>
                        Switching this sidecar to network root restarts the Tailscale tunnel and temporarily takes
                        its Tailscale IP offline. Services and clients connecting over that IP, including
                        databases, lose connectivity until the sidecar re-authenticates. The service network
                        namespace will depend on this sidecar staying online. Switching proceeds only after
                        backend checks confirm the login server is reachable.
                    </span>
                </div>
            )}
        </div>
    )
}
