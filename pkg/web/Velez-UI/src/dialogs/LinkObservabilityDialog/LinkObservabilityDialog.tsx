import {useEffect, useState} from "react"
import {Toggle} from "@vervstack/chures"

import cls from "@/dialogs/LinkObservabilityDialog/LinkObservabilityDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {
    UpdateServiceObservabilityMutation,
    useObservabilityConfigQuery,
    useServiceObservabilityQuery,
    useVelezGrafanaInstancesQuery,
} from "@/processes/queries/observability.ts"
import {formatGrafanaLinkStatus} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import AnimatedReveal from "@/components/AnimatedReveal/AnimatedReveal.tsx"
import Button from "@/components/base/Button.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import ServiceGrafanaSection from "@/dialogs/LinkObservabilityDialog/components/ServiceGrafanaSection.tsx"
import ServiceMetricsSection from "@/dialogs/LinkObservabilityDialog/components/ServiceMetricsSection.tsx"
import {
    buildServiceObservabilityRequest,
    validateServiceObservabilityForm,
} from "@/dialogs/LinkObservabilityDialog/processes/buildServiceObservabilityRequest.ts"
import type {ServiceGrafanaSource} from "@/dialogs/LinkObservabilityDialog/processes/buildServiceObservabilityRequest.ts"

interface Props {
    serviceName: string
}

export default function LinkObservabilityDialog({serviceName}: Props) {
    const configQuery = useObservabilityConfigQuery()
    const obsQuery = useServiceObservabilityQuery(serviceName, true)
    const grafanaInstancesQuery = useVelezGrafanaInstancesQuery()
    const updateService = UpdateServiceObservabilityMutation()
    const {CloseDialog, LockClosing, UnlockClosing} = useDialog()
    const toaster = useToaster()

    const [initialized, setInitialized] = useState(false)
    const [source, setSource] = useState<ServiceGrafanaSource>("plugin-default")
    const [instanceServiceName, setInstanceServiceName] = useState("")
    const [externalUrl, setExternalUrl] = useState("")
    const [browserUrl, setBrowserUrl] = useState("")

    const [metricsEnabled, setMetricsEnabled] = useState(false)
    const [metricsTouched, setMetricsTouched] = useState(false)
    const [clearMetrics, setClearMetrics] = useState(false)
    const [metricsPort, setMetricsPort] = useState("")
    const [metricsPath, setMetricsPath] = useState("/metrics")

    const [logScrapeDraft, setLogScrapeDraft] = useState<boolean | undefined>(undefined)
    const [saveError, setSaveError] = useState<string | undefined>(undefined)

    useEffect(() => {
        if (initialized || !configQuery.data || !obsQuery.data) return
        const pluginLink = configQuery.data.config?.grafanaLink
        setInstanceServiceName(pluginLink?.source === "instance" ? (pluginLink.serviceName ?? "") : "")
        setExternalUrl(pluginLink?.source === "external" ? (pluginLink.externalUrl ?? "") : "")

        const svc = obsQuery.data.observability
        const currentPort = svc?.metricsPort ?? 0
        setMetricsPort(currentPort > 0 ? String(currentPort) : "")
        setMetricsEnabled(currentPort > 0)
        setInitialized(true)
    }, [initialized, configQuery.data, obsQuery.data])

    function handleSourceChange(next: ServiceGrafanaSource) {
        setSource(next)
    }

    function handleExternalUrlChange(value: string) {
        setExternalUrl(value)
        if (saveError) setSaveError(undefined)
    }

    function handleClearMetricsChange(checked: boolean) {
        setClearMetrics(checked)
        if (!checked) setMetricsTouched(true)
    }

    function handleSave() {
        const state = {
            serviceName,
            source,
            instanceServiceName,
            externalUrl,
            browserUrl,
            metricsTouched,
            metricsEnabled,
            clearMetrics,
            metricsPort,
            metricsPath,
            logScrapeEnabled: logScrapeDraft,
        }
        const errors = validateServiceObservabilityForm(state)
        if (errors.length > 0) {
            setSaveError(errors[0])
            toaster.bake({title: "Check observability settings", description: errors[0], level: "Warn"})
            return
        }

        setSaveError(undefined)
        LockClosing()
        updateService.mutateAsync(buildServiceObservabilityRequest(state))
            .then(() => {
                toaster.bake({title: "Observability updated", description: serviceName, level: "Info"})
                UnlockClosing()
                CloseDialog()
            })
            .catch((err: Error) => {
                setSaveError(err.message || "Failed to update service observability")
                toaster.catchGrpc(err)
            })
            .finally(() => UnlockClosing())
    }

    const isPending = updateService.isPending
    const instances = (grafanaInstancesQuery.data?.instances ?? [])
        .map((item) => {
            const id = item.serviceName || item.name || ""
            const label = item.displayName || item.name || id
            return {id, name: label === id ? id : `${label} (${id})`}
        })
        .filter((option) => option.id)
    const effectiveLogScrape = logScrapeDraft ?? obsQuery.data?.observability?.logs?.scrapingEnabled ?? true

    return (
        <div className={cls.LinkObservabilityDialogContainer} role="dialog" aria-modal="true" aria-label="Observability settings">
            <DialogShell title={`Observability settings — ${serviceName}`} onClose={isPending ? undefined : CloseDialog}>
                <div className={cls.FieldsWrapper}>
                    <ServiceGrafanaSection
                        values={{source, instanceServiceName, externalUrl, browserUrl}}
                        handlers={{
                            onSourceChange: handleSourceChange,
                            onInstanceChange: setInstanceServiceName,
                            onExternalUrlChange: handleExternalUrlChange,
                            onBrowserUrlChange: setBrowserUrl,
                        }}
                        instances={instances}
                        instancesLoading={grafanaInstancesQuery.isLoading}
                        pluginDefaultText={formatGrafanaLinkStatus(configQuery.data?.config?.grafanaLink)}
                    />
                    <ServiceMetricsSection
                        values={{metricsEnabled, metricsPort, metricsPath, clearMetrics, metricsTouched}}
                        handlers={{
                            onEnabledChange: (checked) => {
                                setMetricsEnabled(checked)
                                setMetricsTouched(true)
                            },
                            onPortChange: (port) => {
                                setMetricsPort(port)
                                setMetricsTouched(true)
                            },
                            onPathChange: (path) => {
                                setMetricsPath(path)
                                setMetricsTouched(true)
                            },
                            onClearChange: handleClearMetricsChange,
                        }}
                    />
                    <section className={cls.Section}>
                        <h3 className={cls.SectionTitle}>Log collection</h3>
                        <Toggle
                            label="Scrape logs for this service"
                            checked={effectiveLogScrape}
                            onChange={setLogScrapeDraft}
                        />
                        <p className={cls.HintText}>
                            Updates this service in the global allow/deny policy of Velez-managed Alloy and applies via
                            reload without restarting services.
                        </p>
                    </section>

                    <AnimatedReveal open={Boolean(saveError)}>
                        <p className={cls.ErrorText} role="alert">{saveError}</p>
                    </AnimatedReveal>

                    <div className={cls.ActionsRow}>
                        <Button variant="secondary" onClick={CloseDialog} disabled={isPending}>Cancel</Button>
                        <Button variant="primary" onClick={handleSave} disabled={isPending || !initialized}>
                            {isPending ? "Saving…" : "Save"}
                        </Button>
                    </div>
                </div>
            </DialogShell>
        </div>
    )
}
