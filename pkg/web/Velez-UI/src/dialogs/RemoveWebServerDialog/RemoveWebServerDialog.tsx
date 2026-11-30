import {useRef, useState} from "react"
import {useQueryClient} from "@tanstack/react-query"
import {ConfirmDialog} from "@vervstack/chures"

import {SERVICES_QUERY_KEY} from "@/processes/queries/services.ts"
import {useDropWebServerMutation, useGetWebServerQuery, WEB_SERVERS_QUERY_KEY} from "@/processes/queries/webserver.ts"
import Button from "@/components/base/Button.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

interface Props {
    serviceName: string
    onClose(): void
    onRemoved(): void
}

export default function RemoveWebServerDialog({serviceName, onClose, onRemoved}: Props) {
    const [isConfirmed, setIsConfirmed] = useState(false)
    const hasConfirmed = useRef(false)
    const queryClient = useQueryClient()
    const {mutateAsync} = useDropWebServerMutation()
    const {data, isError, refetch} = useGetWebServerQuery(serviceName)
    const instance = data?.instance

    function handleConfirm() {
        hasConfirmed.current = true
        setIsConfirmed(true)
    }

    function handleConfirmClose() {
        // ConfirmDialog also calls onClose after confirmation. Keep the progress screen open.
        if (!hasConfirmed.current) onClose()
    }

    function startDrop() {
        return mutateAsync({name: serviceName})
    }

    async function handleTaskDone() {
        await Promise.all([
            queryClient.invalidateQueries({queryKey: WEB_SERVERS_QUERY_KEY}),
            queryClient.invalidateQueries({queryKey: SERVICES_QUERY_KEY}),
        ])
    }

    if (isConfirmed) {
        return (
            <DialogShell title="Remove WebServer" isFlush>
                <TaskProgressScreen
                    title="Removing WebServer"
                    metaLine={serviceName}
                    start={startDrop}
                    onTaskDone={handleTaskDone}
                    onSuccess={onRemoved}
                    onClose={onClose}
                />
            </DialogShell>
        )
    }

    if (!instance) {
        return (
            <DialogShell title="Remove WebServer">
                {isError ? <QueryErrorState message="Failed to load WebServer." onRetry={refetch}/> : <p>Loading WebServer…</p>}
                <Button variant="secondary" onClick={onClose}>Cancel</Button>
            </DialogShell>
        )
    }

    return (
        <ConfirmDialog
            danger
            title={instance.isAdopted ? "Detach WebServer?" : "Remove WebServer?"}
            message={instance.isAdopted
                ? `Velez will detach ${serviceName} and leave nginx running. On a single node, this restores the original container and reattaches its sidecars.`
                : `The ${serviceName} WebServer container will be removed. Its configuration volume will be kept.`}
            confirmLabel={instance.isAdopted ? "Detach" : "Remove"}
            onConfirm={handleConfirm}
            onClose={handleConfirmClose}
        />
    )
}
