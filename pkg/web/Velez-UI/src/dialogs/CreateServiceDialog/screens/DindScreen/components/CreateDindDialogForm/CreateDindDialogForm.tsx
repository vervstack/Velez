import {useEffect, useState} from "react"
import {Checkbox} from "@vervstack/chures"

// eslint-disable-next-line max-len
import cls from "@/dialogs/CreateServiceDialog/screens/DindScreen/components/CreateDindDialogForm/CreateDindDialogForm.module.css"
import type {CreateDindRequest} from "@/app/api/velez/dind_api.pb"
import {dindsService} from "@/processes/api/dinds.ts"
import {useSysboxStatusQuery} from "@/processes/queries/settings.ts"
import {validateDnsInstanceName} from "@/processes/mappings/instanceName.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import AnimatedReveal from "@/components/AnimatedReveal/AnimatedReveal.tsx"
import DindPortRangesEditor from "@/widgets/DindPortRangesEditor/DindPortRangesEditor.tsx"
import {rowsToRanges, socketPortError} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"
import type {PortRow} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"
import {buildCreateDindRequest} from "@/widgets/CreateDindForm/processes/buildCreateDindRequest.ts"

const SYSBOX_DESCRIPTION =
    "Recommended for public repositories. Runs the Docker daemon without --privileged. " +
    "Turn off only for fully trusted private repositories — the daemon then runs privileged."
const SYSBOX_UNAVAILABLE_DESCRIPTION =
    "Sysbox is not installed on this host (sysbox-runc runtime is not registered). " +
    "Install it and check Settings → Sandbox to enable Sysbox isolation."

interface Props {
    onSubmit(req: CreateDindRequest): void
    onCancel(): void
}

export default function CreateDindDialogForm({onSubmit, onCancel}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const environment = ""
    const sysboxStatus = useSysboxStatusQuery()
    const isSysboxAvailable = Boolean(sysboxStatus.data?.isRuntimeRegistered)
    const [isSysboxEnabled, setIsSysboxEnabled] = useState(false)

    const [portRows, setPortRows] = useState<PortRow[]>([])
    const [exposeSocket, setExposeSocket] = useState(false)
    const [socketHostPort, setSocketHostPort] = useState("")
    const [isChecking, setIsChecking] = useState(false)
    const [checkError, setCheckError] = useState("")
    const ports = rowsToRanges(portRows)
    const socketError = exposeSocket ? socketPortError(socketHostPort, ports.ranges) : ""
    const nameError = validateDnsInstanceName(name)
    const effectiveSysbox = isSysboxAvailable && isSysboxEnabled
    const req = buildCreateDindRequest({
        name, environment, isSysboxEnabled: effectiveSysbox, exposeSocket, socketHostPort, portRanges: ports.ranges,
    })

    useEffect(() => {
        if (sysboxStatus.data) setIsSysboxEnabled(Boolean(sysboxStatus.data.isRuntimeRegistered))
    }, [sysboxStatus.data])

    function handleCreate() {
        if (!req || ports.error || socketError) return
        setIsChecking(true)
        setCheckError("")
        dindsService.checkDindPorts({
            portRanges: ports.ranges,
            socketHostPort: exposeSocket && socketHostPort.trim() ? Number(socketHostPort) : undefined,
            excludeDindName: "",
            environment: environment.trim() || undefined,
        }).then((result) => {
            if (result.reason || result.occupiedPorts?.length) {
                setCheckError(result.reason || `Ports unavailable on host: ${result.occupiedPorts?.join(", ")}`)
                return
            }
            onSubmit(req)
        }).catch((error: Error) => setCheckError(error.message || "Failed to check ports."))
            .finally(() => setIsChecking(false))
    }

    return (
        <div className={cls.CreateDindDialogFormContainer}>
            <div className={cls.FieldsWrapper}>
                <Input label="Name" inputValue={name} onChange={setName}
                       onLeave={() => setIsNameTouched(true)}
                       error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}/>
                <Checkbox label="Sysbox isolation" checked={effectiveSysbox} onChange={setIsSysboxEnabled}
                          disabled={!isSysboxAvailable || isChecking}/>
                <p className={cls.Description}>
                    {sysboxStatus.isLoading || isSysboxAvailable
                        ? SYSBOX_DESCRIPTION
                        : SYSBOX_UNAVAILABLE_DESCRIPTION}
                </p>
                <DindPortRangesEditor rows={portRows} onChange={setPortRows} disabled={isChecking}/>
                <AnimatedReveal open={Boolean(ports.error)}>
                    {ports.error && <p role="alert" className={cls.Alert}>{ports.error}</p>}
                </AnimatedReveal>
                <Checkbox label="Expose Docker socket with mTLS" checked={exposeSocket} onChange={setExposeSocket}/>
                <AnimatedReveal open={exposeSocket}>
                    <Input label="Host port for Docker socket" inputValue={socketHostPort}
                           onChange={setSocketHostPort} placeholder="Auto (random free port)"/>
                    <p className={cls.Description}>
                        Leave the port empty to assign a free host port automatically. The daemon socket requires Velez
                        client certificates; private TCP runners on the daemon network need them too when mTLS is on.
                    </p>
                    <AnimatedReveal open={Boolean(socketHostPort && socketError)}>
                        {socketHostPort && socketError && <p role="alert" className={cls.Alert}>{socketError}</p>}
                    </AnimatedReveal>
                </AnimatedReveal>
                <AnimatedReveal open={Boolean(checkError)}>
                    {checkError && <p role="alert" className={cls.Alert}>{checkError}</p>}
                </AnimatedReveal>
            </div>

            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={onCancel}>Cancel</Button>
                <Button variant="primary" onClick={handleCreate}
                        disabled={!req || !!ports.error || !!socketError || isChecking}>
                    {isChecking ? "Checking ports…" : "Create"}
                </Button>
            </div>
        </div>
    )
}
