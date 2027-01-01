import {useEffect, useState} from "react"
import {Dropdown, DropdownOption, parseGrpcError} from "@vervstack/chures"
import {useQuery} from "@tanstack/react-query"

import cls from "@/dialogs/CreateServiceDialog/screens/RedisScreen/RedisScreen.module.css"
import type {CreateRedisInstanceRequest, CreateRedisInstanceResponse} from "@/app/api/velez/redis_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {useListServicesQuery} from "@/processes/queries/services.ts"
import {CreateRedisInstanceMutation, REDIS_INSTANCES_QUERY_KEY} from "@/processes/queries/redis.ts"
import {controlPlaneService} from "@/processes/api/control_plane.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildCreateRedisRequest,
} from "@/dialogs/CreateServiceDialog/screens/RedisScreen/processes/buildCreateRedisRequest.ts"

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function RedisScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [environment, setEnvironment] = useState("default")
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [ownerService, setOwnerService] = useState("")
    const [submittedReq, setSubmittedReq] = useState<CreateRedisInstanceRequest | null>(null)

    const toaster = useToaster()
    const {CloseDialog} = useDialog()

    const servicesQuery = useListServicesQuery()
    const environmentsQuery = useQuery({
        queryKey: ["control-plane-environments"],
        queryFn: () => controlPlaneService.listEnvironments(),
    })
    const createRedisInstance = CreateRedisInstanceMutation()

    useEffect(() => {
        onBusyChange(submittedReq !== null || createRedisInstance.isPending)
    }, [submittedReq, createRedisInstance.isPending, onBusyChange])

    const nameError = name.trim() ? validateInstanceName(name) : undefined
    const req = buildCreateRedisRequest({name, environment, box, exposePort, port, ownerService})

    const serviceOptions: DropdownOption[] = (servicesQuery.data?.services ?? []).map((s) => ({
        id: s.name ?? "",
        name: s.name ?? "",
    }))

    const environmentOptions: DropdownOption[] = [
        {id: "default", name: "Default environment"},
        ...(environmentsQuery.data?.environments ?? []).map((e) => ({
            id: e.name ?? "",
            name: e.name ?? "",
        })),
    ]

    function handleError(err: unknown) {
        toaster.catchGrpc(parseGrpcError(err))
    }

    function handleOwnerServiceChange(ids: string[]) {
        setOwnerService(ids[0] ?? "")
    }

    function handleEnvironmentChange(ids: string[]) {
        setEnvironment(ids[0] ?? "default")
    }

    function handleCreate() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<CreateRedisInstanceResponse> {
        if (!submittedReq) return Promise.reject(new Error("No pending create request"))
        return createRedisInstance.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        void queryClient.invalidateQueries({queryKey: REDIS_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: ["services"]})
        toaster.bake({title: "Redis instance created", description: name.trim(), level: "Info"})
    }

    function handleBack() {
        setSubmittedReq(null)
    }

    function renderForm() {
        return (
            <div className={cls.RedisScreenContainer} hidden={submittedReq !== null}>
                <div className={cls.FieldsWrapper}>
                    <Input
                        label="Name"
                        inputValue={name}
                        onChange={setName}
                        onLeave={() => setIsNameTouched(true)}
                        disabled={createRedisInstance.isPending}
                        error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}
                    />

                    <Dropdown
                        label="Environment"
                        options={environmentOptions}
                        value={[environment]}
                        onChange={handleEnvironmentChange}
                        isLoading={environmentsQuery.isLoading}
                        onError={handleError}
                        portal
                    />

                    <BoxSelector value={box} onChange={setBox}/>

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
                    <Button variant="secondary" onClick={CloseDialog} disabled={createRedisInstance.isPending}>
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleCreate}
                        disabled={createRedisInstance.isPending || !req || !isPortValid}
                    >
                        {createRedisInstance.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </div>
        )
    }

    return (
        <>
            {renderForm()}
            {submittedReq && (
                <TaskProgressScreen
                    title="Creating Redis"
                    metaLine={submittedReq.name ?? ""}
                    start={handleStart}
                    onSuccess={handleSuccess}
                    onClose={CloseDialog}
                    onBack={handleBack}
                    formatError={formatPublishingError}
                />
            )}
        </>
    )
}
