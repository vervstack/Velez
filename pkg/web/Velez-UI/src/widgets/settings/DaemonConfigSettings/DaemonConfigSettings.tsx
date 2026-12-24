import {useEffect, useRef, useState} from "react"

import cls from "@/widgets/settings/DaemonConfigSettings/DaemonConfigSettings.module.css"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {SetupDaemonConfigMutation, useGetDaemonConfigQuery} from "@/processes/queries/settings.ts"
import DaemonEditor from "@/widgets/settings/DaemonConfigSettings/components/DaemonEditor/DaemonEditor.tsx"

const DAEMON_CONFIG_PATH = "/etc/docker/daemon.json"
const RESTART_POLL_TIMEOUT_MS = 3 * 60 * 1000

export default function DaemonConfigSettings() {
    const toaster = useToaster()
    const [isRestarting, setIsRestarting] = useState(false)
    const [isConfirming, setIsConfirming] = useState(false)
    const [timedOut, setTimedOut] = useState(false)
    const restartStartedAt = useRef<number | null>(null)

    const query = useGetDaemonConfigQuery(isRestarting)
    const setupMutation = SetupDaemonConfigMutation()

    const isMounted = query.data?.isMounted ?? false
    const serverContent = query.data?.content ?? ""
    const isSetupBusy = setupMutation.isPending

    useEffect(() => {
        if (!isRestarting) {
            return
        }
        if (isMounted) {
            setIsRestarting(false)
            restartStartedAt.current = null
            toaster.bake({title: "daemon.json mounted", description: "Velez restarted with daemon.json mounted."})
            return
        }
        if (restartStartedAt.current !== null && Date.now() - restartStartedAt.current > RESTART_POLL_TIMEOUT_MS) {
            setIsRestarting(false)
            setTimedOut(true)
        }
    }, [isRestarting, isMounted, query.dataUpdatedAt, toaster])

    function handleConfirmSetup() {
        setupMutation.mutate(undefined, {
            onSuccess: () => {
                setIsConfirming(false)
                restartStartedAt.current = Date.now()
                setIsRestarting(true)
            },
            onError: (err) => toaster.catchGrpc(err),
        })
    }

    function showSetupConfirm() {
        setTimedOut(false)
        setIsConfirming(true)
    }

    function cancelSetup() {
        setIsConfirming(false)
    }

    function renderUnmounted() {
        if (isConfirming) {
            return (
                <div className={cls.Actions}>
                    <Button variant="primary" disabled={isSetupBusy} onClick={handleConfirmSetup}>Restart Velez</Button>
                    <Button variant="secondary" disabled={setupMutation.isPending} onClick={cancelSetup}>Cancel</Button>
                </div>
            )
        }
        return (
            <div className={cls.Actions}>
                <Button variant="primary" onClick={showSetupConfirm}>Setup now</Button>
            </div>
        )
    }

    function renderContent() {
        if (query.isLoading) {
            return <SkeletonLoader shape="block" height="5rem"/>
        }
        if (isRestarting) {
            return (
                <p className={cls.StatusText} role="status">
                    Velez is restarting with daemon.json mounted. This page will reconnect automatically…
                </p>
            )
        }
        if (isMounted) {
            return <DaemonEditor serverContent={serverContent} onReload={() => query.refetch()}/>
        }
        return (
            <>
                <p className={cls.Description}>
                    Bind host {DAEMON_CONFIG_PATH} into the Velez container so you can view and edit it here.
                    Velez will restart once using its current image.
                </p>
                {timedOut && (
                    <p className={cls.ErrorText} role="alert">
                        Timed out waiting for Velez to come back. Check the node status and retry.
                    </p>
                )}
                {query.isError && !timedOut && (
                    <QueryErrorState message="Failed to load daemon.json state." onRetry={() => query.refetch()}/>
                )}
                {renderUnmounted()}
            </>
        )
    }

    return (
        <div className={cls.DaemonConfigSettingsContainer}>
            <div className={cls.SectionTitle}>Docker daemon.json</div>
            {renderContent()}
        </div>
    )
}
