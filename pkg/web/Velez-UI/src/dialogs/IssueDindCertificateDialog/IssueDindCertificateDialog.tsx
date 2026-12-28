import {useState} from "react"
import {Checkbox} from "@vervstack/chures"

import cls from "@/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import AnimatedReveal from "@/components/AnimatedReveal/AnimatedReveal.tsx"
import {dindsService} from "@/processes/api/dinds.ts"
import {IssueDindCertificateMutation} from "@/processes/queries/dinds.ts"
import {socketPortError} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"

interface Props {
    name: string
    environment?: string
    initialExposeSocket: boolean
    initialSocketHostPort?: number
}

export default function IssueDindCertificateDialog(
    {name, environment, initialExposeSocket, initialSocketHostPort}: Props
) {
    const [exposeSocket, setExposeSocket] = useState(initialExposeSocket)
    const [socketPort, setSocketPort] = useState(initialSocketHostPort ? String(initialSocketHostPort) : "")
    const [error, setError] = useState("")
    const [busy, setBusy] = useState(false)
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const mutation = IssueDindCertificateMutation()

    async function submit() {
        const validation = exposeSocket ? socketPortError(socketPort, []) : ""
        if (validation) { setError(validation); return }
        setBusy(true)
        setError("")
        const socketHostPort = exposeSocket && socketPort.trim() ? Number(socketPort) : undefined
        try {
            const result = await dindsService.checkDindPorts({
                portRanges: [], socketHostPort, excludeDindName: name, environment,
            })
            if (result.reason || result.occupiedPorts?.length) {
                setError(result.reason || `Ports unavailable on host: ${result.occupiedPorts?.join(", ")}`)
                return
            }
            await mutation.mutateAsync({name, environment, enableSocketExposure: exposeSocket, socketHostPort})
            CloseDialog()
            toaster.bake({title: "Certificate issuance queued", description: name, level: "Info"})
        } catch (err) {
            setError(err instanceof Error ? err.message : "Failed to issue certificate.")
        } finally { setBusy(false) }
    }

    return (
        <DialogShell title="Issue mTLS certificate" onClose={busy ? undefined : CloseDialog}>
            <div className={cls.Content}>
                <p>Velez creates and stores CA, server and client certificates.</p>
                <p>Enabling mTLS recreates the outer DinD container with a brief restart. Inner containers and the
                    /var/lib/docker data volume are preserved.</p>
                <p>All TCP access, including on the private network, requires client certificates when mTLS is on.
                    Existing plaintext TCP runners on {name}-net must switch to client certificates.</p>
                <Checkbox label="Expose Docker socket with mTLS" checked={exposeSocket} onChange={setExposeSocket}/>
                <AnimatedReveal open={exposeSocket}>
                    <Input label="Host port for Docker socket" inputValue={socketPort}
                           onChange={setSocketPort} placeholder="Auto (random free port)"/>
                    <p className={cls.Description}>
                        Leave the port empty to assign a free host port automatically.
                    </p>
                </AnimatedReveal>
                <AnimatedReveal open={Boolean(error)}>
                    {error && <p role="alert" className={cls.Alert}>{error}</p>}
                </AnimatedReveal>
                <div className={cls.Actions}>
                    <Button variant="secondary" disabled={busy} onClick={CloseDialog}>Cancel</Button>
                    <Button variant="primary" disabled={busy} onClick={() => void submit()}>Issue and apply</Button>
                </div>
            </div>
        </DialogShell>
    )
}
