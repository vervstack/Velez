import {useState} from "react"
import {Dropdown} from "@vervstack/chures"

import cls from "@/dialogs/AddClickhouseNodeDialog/AddClickhouseNodeDialog.module.css"
import type {AddClickhouseNodeRequest, AddClickhouseNodeResponse} from "@/app/api/velez/clickhouse_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {AddClickhouseNodeMutation, CLICKHOUSE_INSTANCES_QUERY_KEY} from "@/processes/queries/clickhouse.ts"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import Input from "@/components/base/Input.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildAddClickhouseNodeRequest,
} from "@/dialogs/AddClickhouseNodeDialog/processes/buildAddClickhouseNodeRequest.ts"

const ROLE_OPTIONS = [
    {id: "replica", name: "Replica (same shard)"},
    {id: "shard", name: "Shard (new shard)"},
]

interface Props {
    targetName: string
}

export default function AddClickhouseNodeDialog({targetName}: Props) {
    const [name, setName] = useState("")
    const [role, setRole] = useState("replica")
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [reachableHost, setReachableHost] = useState("")
    const [raftReachableHost, setRaftReachableHost] = useState("")
    const [nativePort, setNativePort] = useState("")
    const [interserverPort, setInterserverPort] = useState("")
    const [raftPort, setRaftPort] = useState("")
    const [submittedReq, setSubmittedReq] = useState<AddClickhouseNodeRequest | null>(null)

    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const addNode = AddClickhouseNodeMutation()

    const req = buildAddClickhouseNodeRequest(targetName, {
        name, role, box, exposePort, port, reachableHost, raftReachableHost, nativePort, interserverPort, raftPort,
    })

    function handleRoleChange(ids: string[]) {
        setRole(ids[0] ?? "replica")
    }

    function handleSubmit() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<AddClickhouseNodeResponse> {
        if (!submittedReq) return Promise.reject(new Error("no pending add node request"))
        return addNode.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        queryClient.invalidateQueries({queryKey: CLICKHOUSE_INSTANCES_QUERY_KEY})
        queryClient.invalidateQueries({queryKey: ["services"]})
        queryClient.invalidateQueries({queryKey: ["clickhouse-topology"]})
        toaster.bake({title: "ClickHouse node ready", description: name.trim(), level: "Info"})
    }

    function renderForm() {
        return (
            <div className={cls.AddClickhouseNodeDialogContainer}>
                <DialogShell title={`Add ClickHouse node to ${targetName}`} onClose={CloseDialog}>
                    <div className={cls.FieldsWrapper}>
                        <Dropdown label="Role" options={ROLE_OPTIONS} value={[role]} onChange={handleRoleChange}/>
                        <Input label="New node name" inputValue={name} onChange={setName}
                               error={validateInstanceName(name)}/>
                        <BoxSelector value={box} onChange={setBox}/>
                        <PortExposure isExposed={exposePort} value={port} onExposureChange={setExposePort}
                                      onValueChange={setPort} onValidityChange={setIsPortValid}/>
                        <Input label="Reachable host (optional)" inputValue={reachableHost} onChange={setReachableHost}
                               placeholder="Host IP/DNS for cross-machine peers"/>
                        <Input label="Raft reachable host (optional)" inputValue={raftReachableHost}
                               onChange={setRaftReachableHost}/>
                        {reachableHost.trim() && (
                            <div className={cls.PortsGrid}>
                                <Input label="Native host port" inputValue={nativePort} onChange={setNativePort}/>
                                <Input label="Interserver host port" inputValue={interserverPort} onChange={setInterserverPort}/>
                                <Input label="Raft host port" inputValue={raftPort} onChange={setRaftPort}/>
                            </div>
                        )}
                    </div>
                    <div className={cls.ActionsRow}>
                        <Button variant="secondary" onClick={CloseDialog} disabled={addNode.isPending}>Cancel</Button>
                        <Button variant="primary" onClick={handleSubmit}
                                disabled={!req || !isPortValid || addNode.isPending}>
                            {addNode.isPending ? "Adding…" : "Add node"}
                        </Button>
                    </div>
                </DialogShell>
            </div>
        )
    }

    return (
        <>
            {submittedReq === null && renderForm()}
            {submittedReq !== null && (
                <TaskProgressScreen
                    title="Adding ClickHouse node"
                    metaLine={`${submittedReq.name ?? ""} (${submittedReq.role ?? "replica"})`}
                    start={handleStart}
                    onSuccess={handleSuccess}
                    onClose={CloseDialog}
                />
            )}
        </>
    )
}
