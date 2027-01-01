import {useEffect, useState} from "react"

import cls from "@/dialogs/CreateServiceDialog/screens/LokiScreen/LokiScreen.module.css"
import type {CreateLokiInstanceRequest, CreateLokiInstanceResponse} from "@/app/api/velez/loki_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {LOKI_INSTANCES_QUERY_KEY, useCreateLokiInstanceMutation} from "@/processes/queries/loki_aas.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildCreateLokiRequest,
} from "@/dialogs/CreateServiceDialog/screens/LokiScreen/processes/buildCreateLokiRequest.ts"

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function LokiScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(false)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [submittedReq, setSubmittedReq] = useState<CreateLokiInstanceRequest | null>(null)

    const toaster = useToaster()
    const {CloseDialog} = useDialog()
    const createLokiInstance = useCreateLokiInstanceMutation()

    useEffect(() => {
        onBusyChange(submittedReq !== null || createLokiInstance.isPending)
    }, [submittedReq, createLokiInstance.isPending, onBusyChange])

    const nameError = name.trim() ? validateInstanceName(name) : undefined
    const req = buildCreateLokiRequest({name, box, exposePort, port})

    function handleCreate() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<CreateLokiInstanceResponse> {
        if (!submittedReq) return Promise.reject(new Error("No pending create request"))
        return createLokiInstance.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        void queryClient.invalidateQueries({queryKey: LOKI_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: ["services"]})
        toaster.bake({title: "Loki instance created", description: name.trim(), level: "Info"})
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
                        disabled={createLokiInstance.isPending}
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
                    <Button variant="secondary" onClick={CloseDialog} disabled={createLokiInstance.isPending}>
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleCreate}
                        disabled={createLokiInstance.isPending || !req || !isPortValid}
                    >
                        {createLokiInstance.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </div>
            {submittedReq && (
                <TaskProgressScreen
                    title="Creating Loki"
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
