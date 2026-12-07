import {useState} from "react"
import {Dropdown, parseGrpcError} from "@vervstack/chures"

import {ProbeType, type Probe} from "@/app/api/velez/velez_common.pb"
import type {OnboardWebServerResponse} from "@/app/api/velez/webserver_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerScreen/WebServerScreen.module.css"
import probeCls from "./WebServerOnboardScreen.module.css"
import WebServerOnboardReview, {type PreviewBlock} from "@/dialogs/CreateServiceDialog/screens/WebServerOnboardReview/WebServerOnboardReview.tsx"
import {webServerService} from "@/processes/api/webserver.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {ListEnvironmentsQuery} from "@/processes/queries/control_plane.ts"
import {handleOnboardingError, refreshOnboardingCandidates} from "@/processes/queries/services.ts"
import {refreshWebServers} from "@/processes/queries/webserver.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

export interface WebServerOnboardSelection {
    containerName: string
    environment: string
}

interface Props {
    selection?: WebServerOnboardSelection
}

export default function WebServerOnboardScreen({selection}: Props) {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const environments = ListEnvironmentsQuery(!selection)
    const [manualContainerName, setManualContainerName] = useState("")
    const [name, setName] = useState("")
    const [manualEnvironment, setManualEnvironment] = useState("")
    const [isSubmitting, setIsSubmitting] = useState(false)
    const [liveness, setLiveness] = useState<ProbeForm>(defaultProbe)
    const [readiness, setReadiness] = useState<ProbeForm>(defaultProbe)
    const [preview, setPreview] = useState<PreviewBlock[] | null>(null)
    const [restartNow, setRestartNow] = useState(false)
    const [task, setTask] = useState<OnboardWebServerResponse | null>(null)

    const containerName = selection?.containerName ?? manualContainerName.trim()
    const environment = selection?.environment ?? manualEnvironment
    const serviceName = name.trim() || containerName
    const nameError = validateInstanceName(serviceName)
    const canSubmit = Boolean(containerName) && !nameError && !isSubmitting && isProbeValid(liveness) && isProbeValid(readiness)
    const options = (environments.data?.environments ?? []).map((env) => ({
        id: env.name ?? "",
        name: env.name ?? "",
    }))

    async function review(shouldRestart: boolean) {
        if (!canSubmit) return
        setIsSubmitting(true)
        try {
            const response = await webServerService.getOnboardPreview({
                containerName,
                environment: environment || undefined,
                livenessProbe: toProbe(liveness),
                readinessProbe: toProbe(readiness),
            })
            setRestartNow(shouldRestart)
            setPreview(response.blocks ?? [])
        } catch (err) {
            const error = parseGrpcError(err)
            handleOnboardingError(error.message)
            toaster.catchGrpc(error)
        } finally {
            setIsSubmitting(false)
        }
    }

    async function onboard() {
        if (!canSubmit) return
        setIsSubmitting(true)
        try {
            const response = await webServerService.onboardWebServer({
                containerName,
                name: name.trim() || undefined,
                environment: environment || undefined,
                restartNow,
                livenessProbe: toProbe(liveness),
                readinessProbe: toProbe(readiness),
            })
            if (response.action) {
                setTask(response)
            } else {
                await handleTaskDone()
                CloseDialog()
            }
        } catch (err) {
            const error = parseGrpcError(err)
            handleOnboardingError(error.message)
            toaster.catchGrpc(error)
        } finally {
            setIsSubmitting(false)
        }
    }

    function handleBack() {
        setTask(null)
    }

    async function handleTaskDone() {
        await Promise.all([refreshWebServers(), refreshOnboardingCandidates()])
    }

    if (task) {
        return (
            <TaskProgressScreen
                title="Onboarding WebServer"
                metaLine={serviceName}
                start={() => Promise.resolve(task)}
                onTaskDone={handleTaskDone}
                onClose={CloseDialog}
                onBack={handleBack}
                onError={handleOnboardingError}
            />
        )
    }

    if (preview) {
        return <WebServerOnboardReview blocks={preview} isSubmitting={isSubmitting} onBack={() => setPreview(null)} onOnboard={() => void onboard()}/>
    }

    return (
        <div className={cls.WebServerScreenContainer}>
            {selection
                ? <p>Docker container <strong>{containerName}</strong> · Environment {environment || "Default"}</p>
                : <Input
                    label="Docker container name"
                    inputValue={manualContainerName}
                    onChange={setManualContainerName}
                />
            }
            <Input label="Service name (optional)" inputValue={name} onChange={setName} error={nameError}/>
            {!selection && (environments.isError ? (
                <QueryErrorState message="Failed to load environments." onRetry={environments.refetch}/>
            ) : (
                <Dropdown
                    label="Environment"
                    placeholder="Default"
                    options={options}
                    value={environment ? [environment] : []}
                    onChange={(ids) => setManualEnvironment(ids[0] ?? "")}
                    isLoading={environments.isLoading}
                    onError={(err) => toaster.catchGrpc(parseGrpcError(err))}
                    portal
                />
            ))}
            <details className={probeCls.Probes}><summary>Health probes</summary>
                <ProbeFields title="Liveness" value={liveness} onChange={setLiveness}/>
                <ProbeFields title="Readiness" value={readiness} onChange={setReadiness}/>
            </details>
            <p>On a single node, nginx and containers sharing its network namespace restart when adoption is applied.
                In cluster mode, Velez binds the running container immediately.</p>
            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={CloseDialog}>Cancel</Button>
                <Button variant="secondary" onClick={() => void review(false)} disabled={!canSubmit}>
                    Restart later
                </Button>
                <Button variant="primary" onClick={() => void review(true)} disabled={!canSubmit}>
                    Restart now
                </Button>
            </div>
        </div>
    )
}

interface ProbeForm {
    type: string
    path: string
    status: string
    command: string
    port: string
    interval: string
    timeout: string
    retries: string
}

const defaultProbe: ProbeForm = {type: "", path: "/", status: "200", command: "", port: "80", interval: "5", timeout: "3", retries: "12"}

function isProbeValid(value: ProbeForm): boolean {
    if (!value.type) return true
    const numbers = [value.interval, value.timeout, value.retries]
    if (numbers.some((n) => !/^\d+$/.test(n) || Number(n) > 4294967295) || Number(value.interval) < 1) return false
    if (value.type === ProbeType.HTTP) return Boolean(value.path.trim()) && /^\d+$/.test(value.status) && Number(value.status) <= 4294967295
    if (value.type === ProbeType.EXEC) return Boolean(value.command.trim())
    return /^\d+$/.test(value.port) && Number(value.port) >= 1 && Number(value.port) <= 65535
}

function toProbe(value: ProbeForm): Probe | undefined {
    if (!value.type) return undefined
    const timing = {intervalSecond: Number(value.interval), timeoutSecond: Number(value.timeout), retries: Number(value.retries)}
    if (value.type === ProbeType.HTTP) return {...timing, type: ProbeType.HTTP, httpTarget: {path: value.path, expectedStatus: Number(value.status)}}
    if (value.type === ProbeType.EXEC) return {...timing, type: ProbeType.EXEC, execTarget: {command: value.command}}
    return {...timing, type: ProbeType.TCP, tcpTarget: {port: Number(value.port)}}
}

function ProbeFields({title, value, onChange}: {title: string, value: ProbeForm, onChange: (value: ProbeForm) => void}) {
    function update(key: keyof ProbeForm, field: string) { onChange({...value, [key]: field}) }
    return <details className={probeCls.Probe}>
        <summary>{title}</summary>
        <Dropdown label="Type" options={[{id: "", name: "None"}, {id: ProbeType.HTTP, name: "HTTP"}, {id: ProbeType.EXEC, name: "Exec"}, {id: ProbeType.TCP, name: "TCP"}]} value={value.type ? [value.type] : []} onChange={(ids) => update("type", ids[0] ?? "")} portal/>
        {value.type === ProbeType.HTTP && <><Input label="Path" inputValue={value.path} onChange={(v) => update("path", v)}/><Input label="Expected status" inputValue={value.status} onChange={(v) => update("status", v)}/></>}
        {value.type === ProbeType.EXEC && <Input label="Command" inputValue={value.command} onChange={(v) => update("command", v)}/>}
        {value.type === ProbeType.TCP && <Input label="Port" inputValue={value.port} onChange={(v) => update("port", v)}/>}
        {value.type && <><Input label="Interval (seconds)" inputValue={value.interval} onChange={(v) => update("interval", v)}/><Input label="Timeout (seconds)" inputValue={value.timeout} onChange={(v) => update("timeout", v)}/><Input label="Retries" inputValue={value.retries} onChange={(v) => update("retries", v)}/>{!isProbeValid(value) && <p>Enter valid probe values.</p>}</>}
    </details>
}
