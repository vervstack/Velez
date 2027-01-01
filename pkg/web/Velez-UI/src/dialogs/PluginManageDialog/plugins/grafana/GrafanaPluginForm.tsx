import {useEffect, useRef, useState} from "react"
import {useQueryClient} from "@tanstack/react-query"
import cn from "classnames"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {
    DeployGrafanaStackMutation,
    OBSERVABILITY_CONFIG_QUERY_KEY,
    PLUGINS_QUERY_KEY,
    UpdateObservabilityConfigMutation,
    useObservabilityConfigQuery,
    useVelezGrafanaInstancesQuery,
    useVelezLokiInstancesQuery,
    useVelezTempoInstancesQuery,
    useVelezVictoriaMetricsInstancesQuery,
    VELEZ_GRAFANA_OPTIONS_KEY,
} from "@/processes/queries/observability.ts"
import type {CreateGrafanaInstanceRequest} from "@/processes/api/observability.ts"
import type {GrafanaFormDraft} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import {
    buildConfigFromDraft,
    draftFromConfig,
    validateGrafanaFormDraft,
} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import type {InstancePickerOption} from "@/dialogs/PluginManageDialog/plugins/grafana/components/ToolLinkFields.tsx"
import GrafanaConnectionSection from "@/dialogs/PluginManageDialog/plugins/grafana/components/GrafanaConnectionSection.tsx"
import DeployGrafanaSection from "@/dialogs/PluginManageDialog/plugins/grafana/components/DeployGrafanaSection.tsx"
import UrlTemplatesSection from "@/dialogs/PluginManageDialog/plugins/grafana/components/UrlTemplatesSection.tsx"
import LogCollectionSection from "@/dialogs/PluginManageDialog/plugins/grafana/components/LogCollectionSection.tsx"
import AnimatedReveal from "@/components/AnimatedReveal/AnimatedReveal.tsx"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"

interface InstanceLike {
    serviceName?: string
    name?: string
    displayName?: string
}

function toInstanceOptions(instances?: InstanceLike[]): InstancePickerOption[] {
    const options: InstancePickerOption[] = []
    for (const item of instances ?? []) {
        const serviceId = item.serviceName || item.name || ""
        if (!serviceId) continue
        const label = item.displayName || item.name || serviceId
        options.push({id: serviceId, name: label === serviceId ? label : `${label} (${serviceId})`})
    }
    return options
}

export default function GrafanaPluginForm() {
    const configQuery = useObservabilityConfigQuery()
    const grafanaInstancesQuery = useVelezGrafanaInstancesQuery()
    const lokiInstancesQuery = useVelezLokiInstancesQuery()
    const vmInstancesQuery = useVelezVictoriaMetricsInstancesQuery()
    const tempoInstancesQuery = useVelezTempoInstancesQuery()
    const updateConfig = UpdateObservabilityConfigMutation()
    const deployGrafana = DeployGrafanaStackMutation()
    const queryClient = useQueryClient()
    const toaster = useToaster()
    const {CloseDialog, LockClosing, UnlockClosing} = useDialog()

    const [draft, setDraft] = useState<GrafanaFormDraft | null>(null)
    const [initialized, setInitialized] = useState(false)
    const [attemptedSave, setAttemptedSave] = useState(false)
    const [saveError, setSaveError] = useState<string | undefined>(undefined)
    const lastSaveErrorRef = useRef("")

    const [applyTask, setApplyTask] = useState<{entityId: string; action: string} | null>(null)
    const [watchApplyTask, setWatchApplyTask] = useState(false)
    const [deployRequest, setDeployRequest] = useState<CreateGrafanaInstanceRequest | null>(null)

    useEffect(() => {
        if (!initialized && !configQuery.isLoading && !configQuery.isError) {
            setDraft(draftFromConfig(configQuery.data?.config))
            setInitialized(true)
        }
    }, [initialized, configQuery.isLoading, configQuery.isError, configQuery.data])

    function handleDraftPatch(patch: Partial<GrafanaFormDraft>) {
        setDraft((current) => (current ? {...current, ...patch} : current))
    }

    function handleSave() {
        if (!draft || updateConfig.isPending) return
        setAttemptedSave(true)
        const errors = validateGrafanaFormDraft(draft)
        if (errors.length > 0) {
            lastSaveErrorRef.current = errors[0]
            setSaveError(errors[0])
            toaster.bake({title: "Check Grafana settings", description: errors[0], level: "Warn"})
            return
        }

        setSaveError(undefined)
        LockClosing()
        updateConfig.mutateAsync({config: buildConfigFromDraft(draft)})
            .then((res) => {
                toaster.bake({
                    title: "Observability settings saved",
                    description: "Grafana plugin settings updated.",
                    level: "Info",
                })
                setApplyTask(res.entityId && res.action ? {entityId: res.entityId, action: res.action} : null)
                setWatchApplyTask(false)
            })
            .catch((err: Error) => {
                const message = err.message || "Failed to save observability settings"
                lastSaveErrorRef.current = message
                setSaveError(message)
                toaster.catchGrpc(err)
            })
            .finally(() => UnlockClosing())
    }

    function handleDeployRequest(req: CreateGrafanaInstanceRequest) {
        setDeployRequest(req)
    }

    function handleStartDeploy(): Promise<{entityId?: string; action?: string}> {
        if (!deployRequest) return Promise.reject(new Error("No pending Grafana stack deployment"))
        return deployGrafana.mutateAsync(deployRequest)
    }

    function handleDeployTaskDone(): Promise<void> {
        return configQuery.refetch()
            .then((res) => {
                setDraft(draftFromConfig(res.data?.config))
                setInitialized(true)
            })
            .then(() => queryClient.invalidateQueries({queryKey: PLUGINS_QUERY_KEY}))
            .then(() => queryClient.invalidateQueries({queryKey: VELEZ_GRAFANA_OPTIONS_KEY}))
            .then(() => undefined)
    }

    function handleDeploySuccess() {
        toaster.bake({title: "Grafana stack deployed", description: deployRequest?.name ?? "grafana", level: "Info"})
    }

    function handleBackFromDeploy() {
        setDeployRequest(null)
    }

    function handleStartApplyTask(): Promise<{entityId?: string; action?: string}> {
        return Promise.resolve(applyTask ?? {})
    }

    function handleAlloyTaskDone(): Promise<void> {
        return queryClient.invalidateQueries({queryKey: OBSERVABILITY_CONFIG_QUERY_KEY}).then(() => undefined)
    }

    function renderTaskScreen() {
        if (deployRequest) {
            return (
                <TaskProgressScreen
                    title="Deploying Grafana stack"
                    metaLine={deployRequest.name ?? "grafana"}
                    metaLineSecondary="Grafana and selected Velez backends"
                    start={handleStartDeploy}
                    onTaskDone={handleDeployTaskDone}
                    onSuccess={handleDeploySuccess}
                    onClose={CloseDialog}
                    onBack={handleBackFromDeploy}
                />
            )
        }
        if (watchApplyTask && applyTask) {
            return (
                <TaskProgressScreen
                    title="Applying Alloy configuration"
                    metaLine="Velez-managed Alloy log collection"
                    start={handleStartApplyTask}
                    onTaskDone={handleAlloyTaskDone}
                    onClose={CloseDialog}
                    onBack={() => setWatchApplyTask(false)}
                />
            )
        }
        return null
    }

    if (configQuery.isLoading || (!configQuery.isError && !draft)) {
        return (
            <div className={cls.GrafanaFormContainer}>
                <SkeletonLoader shape="block" height="24rem"/>
            </div>
        )
    }

    if (configQuery.isError || !draft) {
        return (
            <div className={cls.GrafanaFormContainer}>
                <p className={cls.ErrorText} role="alert">Failed to load Grafana plugin settings.</p>
                <div className={cls.FooterActions}>
                    <Button variant="secondary" onClick={CloseDialog}>Close</Button>
                    <Button variant="primary" onClick={() => void configQuery.refetch()}>Retry</Button>
                </div>
            </div>
        )
    }

    const taskScreen = renderTaskScreen()
    if (taskScreen) {
        return (
            <div className={cls.GrafanaFormContainer}>
                <div className={cls.ProgressWrapper}>{taskScreen}</div>
            </div>
        )
    }

    return (
        <div className={cls.GrafanaFormContainer}>
            <GrafanaConnectionSection
                draft={draft}
                onPatch={handleDraftPatch}
                savedLink={configQuery.data?.config?.grafanaLink}
                showErrors={attemptedSave}
                instances={{
                    grafana: toInstanceOptions(grafanaInstancesQuery.data?.instances),
                    vm: toInstanceOptions(vmInstancesQuery.data?.instances),
                    loki: toInstanceOptions(lokiInstancesQuery.data?.instances),
                    tempo: toInstanceOptions(tempoInstancesQuery.data?.instances),
                }}
                loading={{
                    grafana: grafanaInstancesQuery.isLoading,
                    vm: vmInstancesQuery.isLoading,
                    loki: lokiInstancesQuery.isLoading,
                    tempo: tempoInstancesQuery.isLoading,
                }}
            />
            <DeployGrafanaSection onDeploy={handleDeployRequest}/>
            <UrlTemplatesSection draft={draft} onPatch={handleDraftPatch}/>
            <LogCollectionSection policy={draft} onPatch={handleDraftPatch}/>

            {applyTask && !watchApplyTask && (
                <div className={cn(cls.NoticeBanner, cls.SuccessBanner)} role="status">
                    <span>Saved. An Alloy configuration apply task was enqueued for Velez-managed collectors.</span>
                    <div className={cls.FooterActions}>
                        <Button variant="secondary" size="action" onClick={() => setWatchApplyTask(true)}>
                            Watch apply task
                        </Button>
                        <Button variant="ghost" size="action" onClick={() => setApplyTask(null)}>Dismiss</Button>
                    </div>
                </div>
            )}

            <AnimatedReveal open={Boolean(saveError)}>
                <p className={cls.ErrorText} role="alert">{saveError ?? lastSaveErrorRef.current}</p>
            </AnimatedReveal>

            <div className={cls.FooterRow}>
                <span className={cls.HintText}>Saving updates Grafana links, URL templates and Alloy log scraping together.</span>
                <div className={cls.FooterActions}>
                    <Button variant="ghost" onClick={CloseDialog} disabled={updateConfig.isPending}>Cancel</Button>
                    <Button variant="primary" onClick={handleSave} disabled={updateConfig.isPending}>
                        {updateConfig.isPending ? "Saving…" : "Save settings"}
                    </Button>
                </div>
            </div>
        </div>
    )
}
