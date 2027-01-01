import {useEffect, useState} from "react"

import cls from "@/dialogs/CreateServiceDialog/screens/GrafanaScreen/GrafanaScreen.module.css"
import type {CreateGrafanaInstanceRequest, CreateGrafanaInstanceResponse} from "@/app/api/velez/grafana_api.pb"
import {queryClient} from "@/app/queryClient.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {validateInstanceName} from "@/processes/mappings/instanceName.ts"
import {
    GRAFANA_INSTANCES_QUERY_KEY,
    useCreateGrafanaInstanceMutation,
} from "@/processes/queries/grafana_aas.ts"
import {LOKI_INSTANCES_QUERY_KEY} from "@/processes/queries/loki_aas.ts"
import {VICTORIAMETRICS_INSTANCES_QUERY_KEY} from "@/processes/queries/victoria_metrics_aas.ts"
import {TEMPO_INSTANCES_QUERY_KEY} from "@/processes/queries/tempo_aas.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import BoxSelector from "@/widgets/BoxSelector/BoxSelector.tsx"
import {DEFAULT_BOX, type Box} from "@/widgets/BoxSelector/processes/boxes.ts"
import PortExposure from "@/widgets/PortExposure/PortExposure.tsx"
import GrafanaStackOptions from "@/dialogs/CreateServiceDialog/screens/GrafanaScreen/GrafanaStackOptions.tsx"
import {formatPublishingError} from "@/widgets/PortExposure/processes/formatPublishingError.ts"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    buildCreateGrafanaRequest,
} from "@/dialogs/CreateServiceDialog/screens/GrafanaScreen/processes/buildCreateGrafanaRequest.ts"

interface Props {
    onBusyChange(isBusy: boolean): void
}

export default function GrafanaScreen({onBusyChange}: Props) {
    const [name, setName] = useState("")
    const [isNameTouched, setIsNameTouched] = useState(false)
    const [box, setBox] = useState<Box>(DEFAULT_BOX)
    const [exposePort, setExposePort] = useState(true)
    const [port, setPort] = useState("")
    const [isPortValid, setIsPortValid] = useState(true)
    const [includeLoki, setIncludeLoki] = useState(true)
    const [includeVictoriaMetrics, setIncludeVictoriaMetrics] = useState(true)
    const [includeTempo, setIncludeTempo] = useState(true)
    const [includeAlloy, setIncludeAlloy] = useState(true)
    const [submittedReq, setSubmittedReq] = useState<CreateGrafanaInstanceRequest | null>(null)

    const toaster = useToaster()
    const {CloseDialog} = useDialog()
    const createGrafanaInstance = useCreateGrafanaInstanceMutation()

    useEffect(() => {
        onBusyChange(submittedReq !== null || createGrafanaInstance.isPending)
    }, [submittedReq, createGrafanaInstance.isPending, onBusyChange])

    const nameError = name.trim() ? validateInstanceName(name) : undefined
    const req = buildCreateGrafanaRequest({
        name, box, exposePort, port, includeLoki, includeVictoriaMetrics, includeTempo, includeAlloy,
    })

    function handleCreate() {
        if (req && isPortValid) setSubmittedReq(req)
    }

    function handleStart(): Promise<CreateGrafanaInstanceResponse> {
        if (!submittedReq) return Promise.reject(new Error("No pending create request"))
        return createGrafanaInstance.mutateAsync(submittedReq)
    }

    function handleSuccess() {
        void queryClient.invalidateQueries({queryKey: GRAFANA_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: LOKI_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: VICTORIAMETRICS_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: TEMPO_INSTANCES_QUERY_KEY})
        void queryClient.invalidateQueries({queryKey: ["services"]})
        toaster.bake({title: "Grafana instance created", description: name.trim(), level: "Info"})
    }

    function handleBack() {
        setSubmittedReq(null)
    }

    return (
        <>
            <div className={cls.GrafanaScreenContainer} hidden={submittedReq !== null}>
                <div className={cls.FieldsWrapper}>
                    <Input
                        label="Name"
                        inputValue={name}
                        onChange={setName}
                        onLeave={() => setIsNameTouched(true)}
                        disabled={createGrafanaInstance.isPending}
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

                    <GrafanaStackOptions
                        includeLoki={includeLoki}
                        includeVictoriaMetrics={includeVictoriaMetrics}
                        includeTempo={includeTempo}
                        includeAlloy={includeAlloy}
                        onLokiChange={setIncludeLoki}
                        onVictoriaMetricsChange={setIncludeVictoriaMetrics}
                        onTempoChange={setIncludeTempo}
                        onAlloyChange={setIncludeAlloy}
                    />
                </div>

                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={createGrafanaInstance.isPending}>
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleCreate}
                        disabled={createGrafanaInstance.isPending || !req || !isPortValid}
                    >
                        {createGrafanaInstance.isPending ? "Creating…" : "Create"}
                    </Button>
                </div>
            </div>
            {submittedReq && (
                <TaskProgressScreen
                    title="Creating Grafana"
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
