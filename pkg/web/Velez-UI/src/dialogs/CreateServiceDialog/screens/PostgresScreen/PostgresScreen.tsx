import {useEffect, useState} from "react"
import {Dropdown, DropdownOption, parseGrpcError} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/PostgresScreen/PostgresScreen.module.css"
import {CreatePgInstanceRequest, CreatePgInstanceResponse} from "@/app/api/velez"
import {queryClient} from "@/app/queryClient.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {ListEnvironmentsQuery} from "@/processes/queries/control_plane.ts"
import {useListServicesQuery} from "@/processes/queries/services.ts"
import {CreatePgInstanceMutation, PG_INSTANCES_QUERY_KEY} from "@/processes/queries/pg_instances.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import Choice from "@/components/base/Choice.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildCreatePgInstanceRequest,
} from "@/dialogs/CreateServiceDialog/screens/PostgresScreen/processes/buildCreatePgInstanceRequest.ts"

const ISOLATION_OPTIONS: Array<{ id: string, title: string, sub?: string, disabled?: boolean }> = [
    {id: "separate_instance", title: "Separate instance"},
    {id: "shared_pool", title: "Shared pool", sub: "Coming soon", disabled: true},
]

function handleIsolationNoop() {
}

function renderIsolationChoice(opt: typeof ISOLATION_OPTIONS[number]) {
    return (
        <Choice
            key={opt.id}
            title={opt.title}
            sub={opt.sub}
            active={opt.id === "separate_instance"}
            disabled={opt.disabled}
            onClick={handleIsolationNoop}
        />
    )
}

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function PostgresScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [environment, setEnvironment] = useState("")
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [ownerService, setOwnerService] = useState("")
    const [submittedReq, setSubmittedReq] = useState<CreatePgInstanceRequest | null>(null)

    const toaster = useToaster()
    const {CloseDialog} = useDialog()

    const environmentsQuery = ListEnvironmentsQuery()
    const servicesQuery = useListServicesQuery()
    const createPgInstance = CreatePgInstanceMutation()

    useEffect(() => {
        onBusyChange(submittedReq !== null || createPgInstance.isPending)
    }, [submittedReq, createPgInstance.isPending])

    const nameError = validateInstanceName(name)
    const req = buildCreatePgInstanceRequest({name, environment, box, exposePort, port, ownerService})

    const environmentOptions: DropdownOption[] = (environmentsQuery.data?.environments ?? []).map((env) => ({
        id: env.name ?? "",
        name: env.name ?? "",
    }))
    const serviceOptions: DropdownOption[] = (servicesQuery.data?.services ?? []).map((s) => ({
        id: s.name ?? "",
        name: s.name ?? "",
    }))

    function handleError(err: unknown) {
        toaster.catchGrpc(parseGrpcError(err))
    }

    function handleEnvironmentChange(ids: string[]) {
        setEnvironment(ids[0] ?? "")
    }

    function handleOwnerServiceChange(ids: string[]) {
        setOwnerService(ids[0] ?? "")
    }

    function handleCreate() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<CreatePgInstanceResponse> {
        if (!submittedReq) {
            return Promise.reject(new Error("no pending create request"))
        }
        return createPgInstance.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        queryClient.invalidateQueries({queryKey: PG_INSTANCES_QUERY_KEY})
        queryClient.invalidateQueries({queryKey: ["services"]})
        toaster.bake({title: "Database created", description: name.trim(), level: "Info"})
    }

    function handleBack() {
        setSubmittedReq(null)
    }

    function renderProgress(req: CreatePgInstanceRequest) {
        return (
            <TaskProgressScreen
                title="Creating database"
                metaLine={req.name ?? ""}
                start={handleStart}
                onSuccess={handleSuccess}
                onClose={CloseDialog}
                onBack={handleBack}
                formatError={formatPublishingError}
            />
        )
    }

    function renderForm() {
        return (
            <div className={cls.PostgresScreenContainer} hidden={submittedReq !== null}>
                <div className={cls.FieldsWrapper}>
                    <Input
                        label="Name"
                        inputValue={name}
                        onChange={setName} onLeave={() => setIsNameTouched(true)}
                        disabled={createPgInstance.isPending}
                        error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}
                    />

                    <Dropdown
                        label="Environment"
                        placeholder="Default"
                        options={environmentOptions}
                        value={environment ? [environment] : []}
                        onChange={handleEnvironmentChange}
                        isLoading={environmentsQuery.isLoading}
                        onError={handleError}
                        portal
                    />

                    <BoxSelector value={box} onChange={setBox}/>

                    <span className={cls.FieldLabel}>Isolation</span>
                    <div className={cls.ChoiceRow}>
                        {ISOLATION_OPTIONS.map(renderIsolationChoice)}
                    </div>

                    <PortExposure
                        isExposed={exposePort}
                        value={port}
                        onExposureChange={setExposePort}
                        onValueChange={setPort}
                        onValidityChange={setIsPortValid}
                    />

                    <Dropdown
                        label="Owner service (optional)"
                        placeholder="None"
                        options={serviceOptions}
                        value={ownerService ? [ownerService] : []}
                        onChange={handleOwnerServiceChange}
                        isLoading={servicesQuery.isLoading}
                        onError={handleError}
                        portal
                    />
                </div>

                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={createPgInstance.isPending}>
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleCreate}
                        disabled={createPgInstance.isPending || !req || !isPortValid}
                    >
                        {createPgInstance.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </div>
        )
    }

    return (
        <>
            {renderForm()}
            {submittedReq && renderProgress(submittedReq)}
        </>
    )
}
