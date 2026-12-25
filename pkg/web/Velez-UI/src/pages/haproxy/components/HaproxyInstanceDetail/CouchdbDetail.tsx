import {useState} from "react"
import {Dropdown} from "@vervstack/chures"
import {useQueryClient} from "@tanstack/react-query"

import type {HaproxyInstance} from "@/app/api/velez/haproxy_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import cls from "@/pages/haproxy/HaproxyPage.module.css"
import {HAPROXY_INSTANCES_QUERY_KEY, useSelectHaproxyMasterMutation} from "@/processes/queries/haproxy.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

interface Props {
    instance: HaproxyInstance
}

export default function CouchdbDetail({instance}: Props) {
    const {OpenDialog, CloseDialog} = useDialog()
    const queryClient = useQueryClient()
    const selectMaster = useSelectHaproxyMasterMutation()
    const [targetOverride, setTargetOverride] = useState<string>()
    const currentTarget = instance.activeCouchdbBackend ?? ""
    const target = targetOverride ?? currentTarget
    const names = instance.couchdbBackendNames ?? []
    const options = names.map((name) => ({id: name, name}))

    function handleTargetChange(ids: string[]) {
        setTargetOverride(ids[0])
    }

    function handleConfirm() {
        const req = {name: instance.name, couchdbBackendName: target}

        function start() {
            return selectMaster.mutateAsync(req)
        }

        function handleSuccess() {
            queryClient.invalidateQueries({queryKey: HAPROXY_INSTANCES_QUERY_KEY})
        }

        function handleClose() {
            setTargetOverride(undefined)
            CloseDialog()
        }

        OpenDialog(
            <DialogShell title="Switch active backend" onClose={handleClose} isFlush>
                <TaskProgressScreen title="Switching HAProxy active backend" metaLine={instance.name ?? ""}
                                    metaLineSecondary={target} start={start} onSuccess={handleSuccess}
                                    onClose={handleClose}/>
            </DialogShell>,
        )
    }

    return (
        <>
            <div className={cls.MasterSelection}>
                <Dropdown label="Switch active backend" options={options} value={target ? [target] : []}
                          onChange={handleTargetChange} portal/>
                <Button variant="primary" onClick={handleConfirm}
                        disabled={instance.status !== "running" || !target || target === currentTarget
                            || !names.includes(target)}>
                    Switch
                </Button>
            </div>
            <p>
                Only redirects HAProxy traffic to the selected CouchDB backend (graceful reload, container keeps
                running). Make sure data is already replicated to that backend before switching. Stop CouchDB from
                the service page yourself when you want to freeze writes.
            </p>
        </>
    )
}
