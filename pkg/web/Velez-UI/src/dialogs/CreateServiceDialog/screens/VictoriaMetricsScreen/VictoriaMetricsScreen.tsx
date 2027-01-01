import {useEffect, useState} from "react"

import cls from "@/dialogs/CreateServiceDialog/screens/VictoriaMetricsScreen/VictoriaMetricsScreen.module.css"
import type {
    CreateVictoriaMetricsInstanceRequest,
    CreateVictoriaMetricsInstanceResponse,
} from "@/app/api/velez/victoria_metrics_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {
    VICTORIAMETRICS_INSTANCES_QUERY_KEY,
    useCreateVictoriaMetricsInstanceMutation,
} from "@/processes/queries/victoria_metrics_aas.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildCreateVictoriaMetricsRequest,
} from "@/dialogs/CreateServiceDialog/screens/VictoriaMetricsScreen/processes/buildCreateVictoriaMetricsRequest.ts"

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function VictoriaMetricsScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [submittedReq, setSubmittedReq] = useState<CreateVictoriaMetricsInstanceRequest | null>(null)

    const toaster = useToaster()
    const {CloseDialog} = useDialog()
    const createVictoriaMetricsInstance = useCreateVictoriaMetricsInstanceMutation()

    useEffect(() => {
        onBusyChange(submittedReq !== null || createVictoriaMetricsInstance.isPending)
    }, [submittedReq, createVictoriaMetricsInstance.isPending, onBusyChange])

    const nameError = name.trim() ? validateInstanceName(name) : undefined
    const req = buildCreateVictoriaMetricsRequest({name, box, exposePort, port})

    function handleCreate() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<CreateVictoriaMetricsInstanceResponse> {
        if (!submittedReq) return Promise.reject(new Error("No pending create request"))
        return createVictoriaMetricsInstance.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        void queryClient.invalidateQueries({queryKey: VICTORIAMETRICS_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: ["services"]})
        toaster.bake({title: "VictoriaMetrics instance created", description: name.trim(), level: "Info"})
    }

    function handleBack() {
        setSubmittedReq(null)
    }

    return (
        <>
            <div className={cls.ScreenContainer} hidden={submittedReq !== null}>
                <div className={cls.FieldsWrapper}>
                    <Input
                        label="Name"
                        inputValue={name}
                        onChange={setName}
                        onLeave={() => setIsNameTouched(true)}
                        disabled={createVictoriaMetricsInstance.isPending}
                        error={nameError || (isNameTouched && !name.trim() ? "Name is required" : undefined)}
                    />

                    <BoxSelector value={box} onChange={setBox}/>

                    <PortExposure
                        isExposed={exposePort}
                        value={port}
                        onExposureChange={setExposePort}
                        onValueChange={setPort}
                        onValidityChange={setIsPortValid}
                    />
                </div>

                <div className={cls.ActionsRow}>
                    <Button
                        variant="secondary"
                        onClick={CloseDialog}
                        disabled={createVictoriaMetricsInstance.isPending}
                    >
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleCreate}
                        disabled={createVictoriaMetricsInstance.isPending || !req || !isPortValid}
                    >
                        {createVictoriaMetricsInstance.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </div>
            {submittedReq && (
                <TaskProgressScreen
                    title="Creating VictoriaMetrics"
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
