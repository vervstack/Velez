import {useEffect, useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/pages/service/widgets/DindSections.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import IssueDindCertificateDialog from "@/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.tsx"
import {dindsService} from "@/processes/api/dinds.ts"
import {SetDindSocketExposureMutation, UpdateDindPortsMutation, useListDindsQuery} from "@/processes/queries/dinds.ts"
import DindPortRangesEditor from "@/widgets/DindPortRangesEditor/DindPortRangesEditor.tsx"
import {initialPortRows, rowsToRanges} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"
import type {PortRow} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"

interface Props { name: string; environment?: string }

export default function DindExposureSection({name, environment}: Props) {
    const dind = useListDindsQuery().data?.dinds?.find(item => item.name === name)
    const [rows, setRows] = useState<PortRow[]>([])
    const [dirty, setDirty] = useState(false)
    const [error, setError] = useState("")
    const [saving, setSaving] = useState(false)
    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()
    const update = UpdateDindPortsMutation()
    const exposure = SetDindSocketExposureMutation()
    const serverRanges = JSON.stringify(dind?.portRanges ?? [])
    const parsed = rowsToRanges(rows)
    useEffect(() => {
        if (!dirty) setRows(initialPortRows(JSON.parse(serverRanges)))
    }, [dirty, serverRanges])

    async function save() {
        if (parsed.error) { setError(parsed.error); return }
        setSaving(true)
        setError("")
        try {
            const result = await dindsService.checkDindPorts({portRanges: parsed.ranges,
                socketHostPort: dind?.socketExposed ? dind.socketHostPort : undefined,
                excludeDindName: name, environment})
            if (result.reason || result.occupiedPorts?.length) {
                setError(result.reason || `Ports unavailable on host: ${result.occupiedPorts?.join(", ")}`)
                return
            }
            await update.mutateAsync({name, environment, portRanges: parsed.ranges})
            setDirty(false)
            toaster.bake({title: "Port update queued — daemon recreating", description: name, level: "Info"})
        } catch (err) { setError(err instanceof Error ? err.message : "Failed to update ports.") }
        finally { setSaving(false) }
    }
    function changeSocket() {
        if (!dind?.socketExposed) {
            OpenDialog(<IssueDindCertificateDialog name={name} environment={environment} initialExposeSocket
                initialSocketHostPort={dind?.socketHostPort}/>)
            return
        }
        async function disable() {
            try {
                await exposure.mutateAsync({name, environment, exposeSocket: false})
                CloseDialog()
                toaster.bake({title: "Socket exposure update queued", description: name, level: "Info"})
            } catch (err) { toaster.catchGrpc(err instanceof Error ? err : new Error(String(err))) }
        }
        OpenDialog(<ConfirmDialog title="Disable socket exposure?" confirmLabel="Disable exposure"
            message={`The socket returns to private tcp://${name}:2375 on ${name}-net. mTLS connections stop.`}
            onConfirm={disable} onClose={CloseDialog}/>)
    }
    function reset() { setRows(initialPortRows(dind?.portRanges)); setDirty(false); setError("") }
    return (
        <section className={cls.Card}>
            <h2 className={cls.Title}>Port exposure</h2>
            <p>TCP ports map 1:1. An inner container must bind the port to be reachable.</p>
            <p>Docker socket: {dind?.socketExposed ? `exposed on host port ${dind.socketHostPort} (mTLS)` :
                "private (internal network only)"}</p>
            <div className={cls.Actions}>
                <Button onClick={changeSocket}>{dind?.socketExposed ? "Disable socket exposure" :
                "Expose socket (mTLS)"}</Button></div>
            <DindPortRangesEditor rows={rows} disabled={saving}
                onChange={(value) => { setRows(value); setDirty(true) }}/>
            {dirty && parsed.error && <p role="alert">{parsed.error}</p>}
            {error && <p role="alert">{error}</p>}
            <div className={cls.Actions}>
                <Button variant="primary" disabled={!dirty || !!parsed.error || saving} onClick={() => void save()}>
                    Save ports
                </Button>
                {dirty && <Button variant="secondary" disabled={saving} onClick={reset}>Reset</Button>}
            </div>
        </section>
    )
}
