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
import {refreshWebServers} from "@/processes/queries/webserver.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

export default function WebServerOnboardScreen() {
    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const environments = ListEnvironmentsQuery()
    const [containerName, setContainerName] = useState("")
    const [name, setName] = useState("")
    const [environment, setEnvironment] = useState("")
    const [isSubmitting, setIsSubmitting] = useState(false)
    const [task, setTask] = useState<OnboardWebServerResponse | null>(null)

    const serviceName = name.trim() || containerName.trim()
    const nameError = validateInstanceName(serviceName)
    const canSubmit = Boolean(containerName.trim()) && !nameError && !isSubmitting
    const options = (environments.data?.environments ?? []).map((env) => ({
        id: env.name ?? "",
        name: env.name ?? "",
    }))

    async function onboard(restartNow: boolean) {
        if (!canSubmit) return
        setIsSubmitting(true)
        try {
            const response = await webServerService.onboardWebServer({
                containerName: containerName.trim(),
                name: name.trim() || undefined,
                environment: environment || undefined,
                restartNow,
            })
            if (response.action) {
                setTask(response)
            } else {
                await refreshWebServers()
                CloseDialog()
            }
        } catch (err) {
            toaster.catchGrpc(parseGrpcError(err))
        } finally {
            setIsSubmitting(false)
        }
    }

    function handleBack() {
        setTask(null)
    }

    if (task) {
        return (
            <TaskProgressScreen
                title="Onboarding WebServer"
                metaLine={serviceName}
                start={() => Promise.resolve(task)}
                onTaskDone={refreshWebServers}
                onClose={CloseDialog}
                onBack={handleBack}
            />
        )
    }

    return (
        <div className={cls.WebServerScreenContainer}>
            <Input label="Docker container name" inputValue={containerName} onChange={setContainerName}/>
            <Input label="Service name (optional)" inputValue={name} onChange={setName} error={nameError}/>
            {environments.isError ? (
                <QueryErrorState message="Failed to load environments." onRetry={environments.refetch}/>
            ) : (
                <Dropdown
                    label="Environment"
                    placeholder="Default"
                    options={options}
                    value={environment ? [environment] : []}
                    onChange={(ids) => setEnvironment(ids[0] ?? "")}
                    isLoading={environments.isLoading}
                    onError={(err) => toaster.catchGrpc(parseGrpcError(err))}
                    portal
                />
            )}
            <p>On a single node, nginx and containers sharing its network namespace restart when adoption is applied.
                In cluster mode, Velez binds the running container immediately.</p>
            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={CloseDialog}>Cancel</Button>
                <Button variant="secondary" onClick={() => void onboard(false)} disabled={!canSubmit}>Restart later</Button>
                <Button variant="primary" onClick={() => void onboard(true)} disabled={!canSubmit}>Restart now</Button>
            </div>
        </div>
    )
}
