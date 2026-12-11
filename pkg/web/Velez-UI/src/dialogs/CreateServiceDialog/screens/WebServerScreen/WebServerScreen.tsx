import {useEffect, useMemo, useState} from "react"
import {Dropdown, parseGrpcError} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/WebServerScreen/WebServerScreen.module.css"
import type {CreateWebServerRequest} from "@/app/api/velez/webserver_api.pb"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {queryClient} from "@/app/queryClient.ts"
import {validateWebServerName} from "@/processes/mappings/instanceName.ts"
import {ListEnvironmentsQuery} from "@/processes/queries/control_plane.ts"
import {SERVICES_QUERY_KEY} from "@/processes/queries/services.ts"
import {useCreateWebServerMutation, WEB_SERVERS_QUERY_KEY} from "@/processes/queries/webserver.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import PortInput from "@/components/base/PortInput.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    parseWebServerPort,
} from "@/dialogs/CreateServiceDialog/screens/WebServerScreen/processes/parseWebServerPort.ts"

const DEFAULT_IMAGE = "nginx:1.31.2"
const INVALID_PORT = "Enter a whole number from 1 to 65535."

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function WebServerScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [image, setImage] = useState(DEFAULT_IMAGE)
    const [http, setHttp] = useState("80")
    const [https, setHttps] = useState("443")
    const [isHttpValid, setIsHttpValid] = useState(false)
    const [isHttpsValid, setIsHttpsValid] = useState(false)
    const [environment, setEnvironment] = useState("")
    const [submitted, setSubmitted] = useState<CreateWebServerRequest | null>(null)

    const {CloseDialog} = useDialog()
    const toaster = useToaster()
    const environmentsQuery = ListEnvironmentsQuery()
    const {mutateAsync} = useCreateWebServerMutation()

    const isBusy = submitted !== null
    useEffect(() => {
        onBusyChange(isBusy)
    }, [isBusy, onBusyChange])

    const environmentOptions = useMemo(() => (environmentsQuery.data?.environments ?? []).map((env) => ({
        id: env.name ?? "",
        name: env.name ?? "",
    })), [environmentsQuery.data])

    const nameError = validateWebServerName(name)
    const httpPort = parseWebServerPort(http)
    const httpsPort = parseWebServerPort(https)
    const httpError = httpPort === undefined ? INVALID_PORT : undefined
    const httpsError = httpsPort === undefined ? INVALID_PORT
        : httpsPort === httpPort ? "HTTP and HTTPS ports must be different." : undefined
    const canCreate = Boolean(name.trim()) && !nameError && !httpError && !httpsError && isHttpValid && isHttpsValid

    function handleEnvironmentChange(ids: string[]) {
        setEnvironment(ids[0] ?? "")
    }

    function handleEnvironmentError(err: unknown) {
        toaster.catchGrpc(parseGrpcError(err))
    }

    function handleCreate() {
        if (!canCreate) return

        setSubmitted({
            name: name.trim(),
            image: image.trim() || undefined,
            httpPort,
            httpsPort,
            environment: environment || undefined,
        })
    }

    function handleBack() {
        setSubmitted(null)
    }

    async function handleTaskDone() {
        await Promise.all([
            queryClient.invalidateQueries({queryKey: WEB_SERVERS_QUERY_KEY}),
            queryClient.invalidateQueries({queryKey: SERVICES_QUERY_KEY}),
        ])
    }

    function renderProgress(req: CreateWebServerRequest) {
        return (
            <TaskProgressScreen
                title="Creating WebServer"
                metaLine={req.name ?? ""}
                start={() => mutateAsync(req)}
                onTaskDone={handleTaskDone}
                onClose={CloseDialog}
                onBack={handleBack}
            />
        )
    }

    function renderEnvironment() {
        if (environmentsQuery.isError) {
            return <QueryErrorState message="Failed to load environments." onRetry={environmentsQuery.refetch}/>
        }

        return (
            <Dropdown
                label="Environment"
                placeholder="Default"
                options={environmentOptions}
                value={environment ? [environment] : []}
                onChange={handleEnvironmentChange}
                isLoading={environmentsQuery.isLoading}
                onError={handleEnvironmentError}
                portal
            />
        )
    }

    if (submitted) return renderProgress(submitted)

    return (
        <div className={cls.WebServerScreenContainer}>
            <Input label="Name" inputValue={name} onChange={setName}
                       onLeave={() => setIsNameTouched(true)}
                       error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}/>
            <Input label="Image" inputValue={image} onChange={setImage} placeholder={DEFAULT_IMAGE}/>
            <PortInput label="HTTP port" value={http === "" ? null : Number(http)}
                onChange={(value) => setHttp(value === null ? "" : String(value))} onValidityChange={setIsHttpValid}/>
            <PortInput label="HTTPS port" value={https === "" ? null : Number(https)}
                onChange={(value) => setHttps(value === null ? "" : String(value))} onValidityChange={setIsHttpsValid}/>
            {httpsError && <span role="alert">{httpsError}</span>}
            {renderEnvironment()}
            <div className={cls.ActionsRow}>
                <Button variant="secondary" onClick={() => openWebServerOnboardDialog()}>
                    Onboard existing container
                </Button>
                <Button variant="secondary" onClick={CloseDialog}>Cancel</Button>
                <Button variant="primary" onClick={handleCreate} disabled={!canCreate}>Create</Button>
            </div>
        </div>
    )
}
