import {useRef, useState} from "react"
import {useQueryClient} from "@tanstack/react-query"
import {ConfirmDialog} from "@vervstack/chures"

import {SERVICES_QUERY_KEY} from "@/processes/queries/services.ts"
import {useDropWebServerMutation, WEB_SERVERS_QUERY_KEY} from "@/processes/queries/webserver.ts"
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

    return (
        <ConfirmDialog
            danger
            title="Remove WebServer?"
            message={`The ${serviceName} WebServer container will be removed. Its configuration volume will be kept.`}
            confirmLabel="Remove"
            onConfirm={handleConfirm}
            onClose={handleConfirmClose}
        />
    )
}
