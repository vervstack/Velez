import {useState} from "react"

import cls from "@/dialogs/AddRedisDialog/AddRedisDialog.module.css"
import type {AddRedisNodeRequest, AddRedisNodeResponse} from "@/app/api/velez/redis_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {queryClient} from "@/app/queryClient.ts"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import Input from "@/components/base/Input.tsx"
import Button from "@/components/base/Button.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import {AddRedisNodeMutation, REDIS_INSTANCES_QUERY_KEY} from "@/processes/queries/redis.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {buildAddRedisNodeRequest} from "@/dialogs/AddRedisDialog/processes/buildAddRedisNodeRequest.ts"

interface Props {
    targetName: string
}

export default function AddRedisDialog({targetName}: Props) {
    const [name, setName] = useState("")
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [sourceEndpoint, setSourceEndpoint] = useState("")
    const [sourcePassword, setSourcePassword] = useState("")
    const [announceHost, setAnnounceHost] = useState("")
    const [announcePort, setAnnouncePort] = useState("")
    const [submittedReq, setSubmittedReq] = useState<AddRedisNodeRequest | null>(null)

    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const addNode = AddRedisNodeMutation()

    const req = buildAddRedisNodeRequest({
        name,
        box,
        exposePort,
        port,
        sourceEndpoint,
        sourcePassword,
        replicaAnnounceHost: announceHost,
        replicaAnnouncePort: announcePort,
    }, targetName)

    function handleSubmit() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<AddRedisNodeResponse> {
        if (!submittedReq) return Promise.reject(new Error("No pending Add node request"))
        return addNode.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        void queryClient.invalidateQueries({queryKey: REDIS_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: ["services"]})
        void queryClient.invalidateQueries({queryKey: ["redis-topology"]})
        toaster.bake({title: "Redis replica added", description: name.trim(), level: "Info"})
    }

    function handleBack() {
        setSubmittedReq(null)
    }

    function renderForm() {
        return (
            <div className={cls.AddRedisDialogContainer}>
                <div className={cls.FieldsWrapper}>
                    <Input
                        label="New node name"
                        inputValue={name}
                        onChange={setName}
                        error={name.trim() ? validateInstanceName(name) : undefined}
                    />
                    <BoxSelector value={box} onChange={setBox}/>
                    <PortExposure
                        isExposed={exposePort}
                        value={port}
                        onExposureChange={setExposePort}
                        onValueChange={setPort}
                        onValidityChange={setIsPortValid}
                    />
                    <Input
                        label="Source master host:port (optional)"
                        inputValue={sourceEndpoint}
                        onChange={setSourceEndpoint}
                        hint="Defaults to the target instance's reachable master endpoint"
                    />
                    <Input
                        label="Source master password (optional)"
                        type="password"
                        inputValue={sourcePassword}
                        onChange={setSourcePassword}
                        hint="Used for external or cross-machine masters whose password differs"
                    />
                    <Input
                        label="Replica announce host (optional)"
                        inputValue={announceHost}
                        onChange={setAnnounceHost}
                        hint="Reachable host/IP advertised for cross-machine links"
                    />
                    <Input
                        label="Replica announce port (optional)"
                        type="number"
                        inputValue={announcePort}
                        onChange={setAnnouncePort}
                    />
                </div>
                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog}>Cancel</Button>
                    <Button variant="primary" onClick={handleSubmit} disabled={!req || !isPortValid}>Add node</Button>
                </div>
            </div>
        )
    }

    return (
        <DialogShell title={`Add node to ${targetName}`} onClose={CloseDialog}>
            {submittedReq ? (
                <TaskProgressScreen
                    title="Adding Redis node"
                    metaLine={submittedReq.name ?? ""}
                    start={handleStart}
                    onSuccess={handleSuccess}
                    onClose={CloseDialog}
                    onBack={handleBack}
                    formatError={formatPublishingError}
                />
            ) : renderForm()}
        </DialogShell>
    )
}
