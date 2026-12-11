import {useEffect, useState} from "react"
import {Checkbox, Dropdown, DropdownOption, parseGrpcError} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/RegistryScreen.module.css"
import {CreateRegistryInstanceResponse} from "@/app/api/velez"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {queryClient} from "@/app/queryClient.ts"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {ListEnvironmentsQuery} from "@/processes/queries/control_plane.ts"
import {useListServicesQuery} from "@/processes/queries/services.ts"
import {
    CreateRegistryInstanceMutation,
    REGISTRY_INSTANCES_QUERY_KEY,
} from "@/processes/queries/registry_instances.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import Choice from "@/components/base/Choice.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {
    buildCreateRegistryInstanceRequest,
} from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/processes/buildCreateRegistryInstanceRequest.ts"
import {
    DEFAULT_REGISTRY_STORAGE,
    isRegistryStorageValid,
    RegistryStorageState,
} from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/processes/registryStorage.ts"
import RegistryDeployProgressScreen from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/components/RegistryDeployProgressScreen/RegistryDeployProgressScreen.tsx"
import RegistryStorageFields
    from "@/dialogs/CreateServiceDialog/screens/RegistryScreen/components/RegistryStorageFields/RegistryStorageFields.tsx"

const BOX_OPTIONS = ["small", "medium", "large"] as const

type Box = typeof BOX_OPTIONS[number]

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function RegistryScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [environment, setEnvironment] = useState("")
    const [box, setBox] = useState<Box>("small")
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [ownerService, setOwnerService] = useState("")
    const [enableUi, setEnableUi] = useState(false)
    const [storage, setStorage] = useState<RegistryStorageState>(DEFAULT_REGISTRY_STORAGE)
    const [task, setTask] = useState<CreateRegistryInstanceResponse | null>(null)
    const [createError, setCreateError] = useState("")

    const toaster = useToaster()
    const {CloseDialog} = useDialog()

    const environmentsQuery = ListEnvironmentsQuery()
    const servicesQuery = useListServicesQuery()
    const createRegistryInstance = CreateRegistryInstanceMutation()

    useEffect(() => {
        onBusyChange(task !== null || createRegistryInstance.isPending)
    }, [task, createRegistryInstance.isPending])

    const nameError = validateInstanceName(name)
    const req = buildCreateRegistryInstanceRequest({
        name, environment, box, exposePort, port, ownerService, enableUi, storage,
    })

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
        setCreateError("")
    }

    function handleOwnerServiceChange(ids: string[]) {
        setOwnerService(ids[0] ?? "")
    }

    function renderBoxChoice(option: Box) {
        function handleClick() {
            setBox(option)
        }

        return <Choice key={option} title={option} active={box === option} onClick={handleClick}/>
    }

    function handleExposureChange(isExposed: boolean) {
        setExposePort(isExposed)
        setCreateError("")
    }

    function handleToggleEnableUi() {
        setEnableUi(!enableUi)
    }

    function handleCreate() {
        if (!req || !isPortValid) return

        setCreateError("")
        createRegistryInstance.mutateAsync(req)
            .then(setTask)
            .catch(function onCreateError(err: Error) {
                setCreateError(formatPublishingError(err.message))
            })
    }

    function handleSuccess() {
        queryClient.invalidateQueries({queryKey: REGISTRY_INSTANCES_QUERY_KEY})
        toaster.bake({title: "Registry created", description: "", level: "Info"})
    }

    function handleBack() {
        setTask(null)
    }

    function renderProgress(task: CreateRegistryInstanceResponse) {
        return (
            <RegistryDeployProgressScreen
                name={task.entityId ?? ""}
                task={task}
                onSuccess={handleSuccess}
                onClose={CloseDialog}
                onBack={handleBack}
            />
        )
    }

    function renderForm() {
        return (
            <div className={cls.RegistryScreenContainer} hidden={task !== null}>
                <div className={cls.FieldsWrapper}>
                    <Input
                        label="Name"
                        inputValue={name}
                        onChange={setName} onLeave={() => setIsNameTouched(true)}
                        disabled={createRegistryInstance.isPending}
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

                    <span className={cls.FieldLabel}>Box</span>
                    <div className={cls.ChoiceRow}>
                        {BOX_OPTIONS.map(renderBoxChoice)}
                    </div>

                    <PortExposure
                        isExposed={exposePort}
                        value={port}
                        onExposureChange={handleExposureChange}
                        onValueChange={setPort}
                        onValidityChange={setIsPortValid}
                    />

                    {!exposePort && (
                        <p>Docker network access requires Velez and the Registry to share a network.</p>
                    )}
                    {createError && <p role="alert">{createError}</p>}

                    <Checkbox label="Enable UI" checked={enableUi} onChange={handleToggleEnableUi}/>

                    <RegistryStorageFields value={storage} bucketPlaceholder={name.trim()} onChange={setStorage}/>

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
                    <Button variant="secondary" onClick={CloseDialog} disabled={createRegistryInstance.isPending}>
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleCreate}
                        disabled={
                            createRegistryInstance.isPending
                            || !req
                            || !isPortValid
                            || !isRegistryStorageValid(storage)
                        }
                    >
                        Create
                    </Button>
                </div>
            </div>
        )
    }

    return (
        <>
            {renderForm()}
            {task && renderProgress(task)}
        </>
    )
}
