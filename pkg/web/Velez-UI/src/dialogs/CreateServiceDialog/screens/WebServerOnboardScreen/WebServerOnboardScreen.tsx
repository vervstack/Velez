import {useState} from "react"
import {Dropdown, parseGrpcError} from "@vervstack/chures"

import type {OnboardWebServerResponse} from "@/app/api/velez/webserver_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import cls from "@/dialogs/CreateServiceDialog/screens/WebServerScreen/WebServerScreen.module.css"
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
    const [task, setTask] = useState<OnboardWebServerResponse | null>(null)

    const containerName = selection?.containerName ?? manualContainerName.trim()
    const environment = selection?.environment ?? manualEnvironment
    const serviceName = name.trim() || containerName
    const nameError = validateInstanceName(serviceName)
    const canSubmit = Boolean(containerName) && !nameError && !isSubmitting
    const options = (environments.data?.environments ?? []).map((env) => ({
        id: env.name ?? "",
        name: env.name ?? "",
    }))

    async function onboard(restartNow: boolean) {
        if (!canSubmit) return
        setIsSubmitting(true)
        try {
            const response = await webServerService.onboardWebServer({
                containerName,
                name: name.trim() || undefined,
                environment: environment || undefined,
                restartNow,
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
            <p>On a single node, nginx and containers sharing its network namespace restart when adoption is applied.
                In cluster mode, Velez binds the running container immediately.</p>
            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={CloseDialog}>Cancel</Button>
                <Button variant="secondary" onClick={() => void onboard(false)} disabled={!canSubmit}>
                    Restart later
                </Button>
                <Button variant="primary" onClick={() => void onboard(true)} disabled={!canSubmit}>
                    Restart now
                </Button>
            </div>
        </div>
    )
}
