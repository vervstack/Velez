import {useEffect, useState} from "react"
import {Dropdown, parseGrpcError} from "@vervstack/chures"

import cls from "@/dialogs/CreateServiceDialog/screens/ClickhouseScreen/ClickhouseScreen.module.css"
import type {CreateClickhouseInstanceRequest, CreateClickhouseInstanceResponse} from "@/app/api/velez/clickhouse_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {useListServicesQuery} from "@/processes/queries/services.ts"
import {CLICKHOUSE_INSTANCES_QUERY_KEY, CreateClickhouseInstanceMutation} from "@/processes/queries/clickhouse.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildCreateClickhouseRequest,
} from "@/dialogs/CreateServiceDialog/screens/ClickhouseScreen/processes/buildCreateClickhouseRequest.ts"

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function ClickhouseScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [environment, setEnvironment] = useState("")
    const [adminUsername, setAdminUsername] = useState("default")
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [ownerService, setOwnerService] = useState("")
    const [submittedReq, setSubmittedReq] = useState<CreateClickhouseInstanceRequest | null>(null)

    const toaster = useToaster()
    const {CloseDialog} = useDialog()
    const servicesQuery = useListServicesQuery()
    const createInstance = CreateClickhouseInstanceMutation()

    useEffect(() => {
        onBusyChange(submittedReq !== null || createInstance.isPending)
    }, [submittedReq, createInstance.isPending])

    const nameError = validateInstanceName(name)
    const req = buildCreateClickhouseRequest({name, environment, box, adminUsername, exposePort, port, ownerService})
    const serviceOptions = (servicesQuery.data?.services ?? []).map((s) => ({id: s.name ?? "", name: s.name ?? ""}))

    function handleError(err: unknown) {
        toaster.catchGrpc(parseGrpcError(err))
    }

    function handleOwnerChange(ids: string[]) {
        setOwnerService(ids[0] ?? "")
    }

    function handleCreate() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<CreateClickhouseInstanceResponse> {
        if (!submittedReq) return Promise.reject(new Error("no pending create request"))
        return createInstance.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        queryClient.invalidateQueries({queryKey: CLICKHOUSE_INSTANCES_QUERY_KEY})
        queryClient.invalidateQueries({queryKey: ["services"]})
        toaster.bake({title: "ClickHouse created", description: name.trim(), level: "Info"})
    }

    function handleBack() {
        setSubmittedReq(null)
    }

    function renderProgress() {
        if (!submittedReq) return null

        return (
            <TaskProgressScreen
                title="Creating ClickHouse"
                metaLine={submittedReq.name ?? ""}
                start={handleStart}
                onSuccess={handleSuccess}
                onClose={CloseDialog}
                onBack={handleBack}
                formatError={formatPublishingError}
            />
        )
    }

    return (
        <>
            <div className={cls.ClickhouseScreenContainer} hidden={submittedReq !== null}>
                <div className={cls.FieldsWrapper}>
                    <Input label="Name" inputValue={name} onChange={setName} error={nameError}/>
                    <Input label="Environment" inputValue={environment} onChange={setEnvironment}
                           placeholder="Default environment"/>
                    <BoxSelector value={box} onChange={setBox}/>
                    <Input label="Admin username" inputValue={adminUsername} onChange={setAdminUsername}/>
                    <PortExposure isExposed={exposePort} value={port} onExposureChange={setExposePort}
                                  onValueChange={setPort} onValidityChange={setIsPortValid}/>
                    <Dropdown
                        label="Owner service (optional)"
                        placeholder="None"
                        options={serviceOptions}
                        value={ownerService ? [ownerService] : []}
                        onChange={handleOwnerChange}
                        isLoading={servicesQuery.isLoading}
                        onError={handleError}
                        portal
                    />
                </div>
                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={createInstance.isPending}>Cancel</Button>
                    <Button variant="primary" onClick={handleCreate}
                            disabled={createInstance.isPending || !req || !isPortValid}>
                        {createInstance.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </div>
            {renderProgress()}
        </>
    )
}
