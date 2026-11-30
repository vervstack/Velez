import type {WebServer} from "@/app/api/velez/webserver_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import {webServerService} from "@/processes/api/webserver.ts"
import {refreshWebServers, useListWebServersQuery} from "@/processes/queries/webserver.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

import cls from "./PendingWebServerAdoptions.module.css"

interface Props {
    search: string
}

export default function PendingWebServerAdoptions({search}: Props) {
    const {OpenDialog, CloseDialog} = useDialog()
    const {data} = useListWebServersQuery()
    const filter = search.trim().toLowerCase()

    function apply(name: string) {
        OpenDialog(
            <DialogShell title="Apply WebServer adoption" isFlush>
                <TaskProgressScreen
                    title="Applying WebServer adoption"
                    metaLine={name}
                    start={() => webServerService.applyOnboarding({name})}
                    onTaskDone={refreshWebServers}
                    onClose={CloseDialog}
                />
            </DialogShell>,
        )
    }

    function renderPending(instance: WebServer) {
        const name = instance.name ?? ""
        return (
            <div className={cls.Row} key={name}>
                <div><strong>{name}</strong><div>WebServer · Pending adoption</div></div>
                <Button variant="secondary" onClick={() => apply(name)}>Apply restart</Button>
            </div>
        )
    }

    return (data?.instances ?? [])
        .filter((instance) => instance.isAdoptionPending && instance.name?.toLowerCase().includes(filter))
        .map(renderPending)
}
