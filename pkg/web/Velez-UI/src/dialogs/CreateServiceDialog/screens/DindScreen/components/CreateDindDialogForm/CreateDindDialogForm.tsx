import {useState} from "react"
import {Checkbox} from "@vervstack/chures"

// eslint-disable-next-line max-len
import cls from "@/dialogs/CreateServiceDialog/screens/DindScreen/components/CreateDindDialogForm/CreateDindDialogForm.module.css"
import type {CreateDindRequest} from "@/app/api/velez/dind_api.pb"
import {dindsService} from "@/processes/api/dinds.ts"
import {validateDnsInstanceName} from "@/processes/mappings/instanceName.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DindPortRangesEditor from "@/widgets/DindPortRangesEditor/DindPortRangesEditor.tsx"
import {rowsToRanges, socketPortError} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"
import type {PortRow} from "@/widgets/DindPortRangesEditor/processes/portRanges.ts"
import {buildCreateDindRequest} from "@/widgets/CreateDindForm/processes/buildCreateDindRequest.ts"

const SYSBOX_DESCRIPTION =
    "Recommended for public repositories. Runs the Docker daemon without --privileged. " +
    "Turn off only for fully trusted private repositories — the daemon then runs privileged."

interface Props {
    onSubmit(req: CreateDindRequest): void
    onCancel(): void
}

export default function CreateDindDialogForm({onSubmit, onCancel}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [environment, setEnvironment] = useState("")
    const [isSysboxEnabled, setIsSysboxEnabled] = useState(true)

    const [portRows, setPortRows] = useState<PortRow[]>([])
    const [exposeSocket, setExposeSocket] = useState(false)
    const [socketHostPort, setSocketHostPort] = useState("")
    const [isChecking, setIsChecking] = useState(false)
    const [checkError, setCheckError] = useState("")
    const ports = rowsToRanges(portRows)
    const socketError = exposeSocket ? socketPortError(socketHostPort, ports.ranges) : ""
    const nameError = validateDnsInstanceName(name)
    const req = buildCreateDindRequest({
        name, environment, isSysboxEnabled, exposeSocket, socketHostPort, portRanges: ports.ranges,
    })

    function handleCreate() {
        if (!req || ports.error || socketError) return
        setIsChecking(true)
        setCheckError("")
        dindsService.checkDindPorts({
            portRanges: ports.ranges,
            socketHostPort: exposeSocket ? Number(socketHostPort) : undefined,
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
                <Input label="Environment (optional)" inputValue={environment} onChange={setEnvironment}/>
                <Checkbox label="Sysbox isolation" checked={isSysboxEnabled} onChange={setIsSysboxEnabled}/>
                <p className={cls.Description}>{SYSBOX_DESCRIPTION}</p>
                <DindPortRangesEditor rows={portRows} onChange={setPortRows} disabled={isChecking}/>
                {ports.error && <p role="alert">{ports.error}</p>}
                <Checkbox label="Expose Docker socket with mTLS" checked={exposeSocket} onChange={setExposeSocket}/>
                {exposeSocket && <Input label="Host port for Docker socket" inputValue={socketHostPort}
                                        onChange={setSocketHostPort} placeholder="2376"/>}
                {exposeSocket && <p className={cls.Description}>
                    The daemon socket requires Velez client certificates. Private TCP runners on the daemon network
                    also need client certificates when mTLS is enabled.
                </p>}
                {exposeSocket && socketHostPort && socketError && <p role="alert">{socketError}</p>}
                {checkError && <p role="alert">{checkError}</p>}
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
