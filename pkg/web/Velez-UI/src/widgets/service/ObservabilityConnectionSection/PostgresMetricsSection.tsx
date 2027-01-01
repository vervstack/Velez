import {useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.module.css"
import {queryClient} from "@/app/queryClient.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import StatusDot from "@/components/base/StatusDot.tsx"
import TaskProgressScreen from "@/widgets/TaskProgressScreen/TaskProgressScreen.tsx"
import {
    isPostgresExporterEnabled,
    SERVICE_OBSERVABILITY_QUERY_KEY,
    useGetServiceObservabilityQuery,
    useSetPostgresMetricsExporterMutation,
} from "@/processes/queries/pg_metrics_exporter.ts"

interface Props {
    serviceName: string
}

function exporterTooltip(enabled: boolean): string {
    return enabled ? "postgres_exporter sidecar is enabled" : "postgres_exporter sidecar is disabled"
}

export default function PostgresMetricsSection({serviceName}: Props) {
    const [pendingEnabled, setPendingEnabled] = useState<boolean | null>(null)

    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()
    const obsQuery = useGetServiceObservabilityQuery(serviceName, true)
    const setExporter = useSetPostgresMetricsExporterMutation()

    const isEnabled = isPostgresExporterEnabled(obsQuery.data)

    function handleConfirm(target: boolean) {
        setPendingEnabled(target)
    }

    function handleRequestToggle() {
        const target = !isEnabled
        OpenDialog(
            <ConfirmDialog
                danger={!target}
                title={target ? "Enable Postgres metrics?" : "Disable Postgres metrics?"}
                message={target
                    ? `Adds a postgres_exporter sidecar to ${serviceName} for VictoriaMetrics scraping. ` +
                      "This Postgres instance's containers may be recreated to apply it; its data volume is preserved."
                    : `Removes the postgres_exporter sidecar from ${serviceName}. ` +
                      "This Postgres instance's containers may be recreated to apply it; its data volume is preserved."}
                confirmLabel={target ? "Enable" : "Disable"}
                onConfirm={() => handleConfirm(target)}
                onClose={CloseDialog}
            />,
        )
    }

    async function handleTaskDone() {
        await Promise.all([
            queryClient.invalidateQueries({queryKey: SERVICE_OBSERVABILITY_QUERY_KEY}),
            queryClient.invalidateQueries({queryKey: ["observability"]}),
            queryClient.invalidateQueries({queryKey: ["service"]}),
            queryClient.invalidateQueries({queryKey: ["services"]}),
        ])
    }

    function handleSuccess() {
        toaster.bake({
            title: pendingEnabled ? "Postgres metrics enabled" : "Postgres metrics disabled",
            description: serviceName,
            level: "Info",
        })
    }

    function resetProgress() {
        setPendingEnabled(null)
        void obsQuery.refetch()
    }

    return (
        <section className={cls.Container} aria-label="Postgres metrics">
            <h2 className={cls.SectionTitle}>Postgres metrics</h2>
            {pendingEnabled !== null ? (
                <div className={cls.PgProgress}>
                    <TaskProgressScreen
                        title={pendingEnabled ? "Enabling Postgres metrics" : "Disabling Postgres metrics"}
                        metaLine={serviceName}
                        start={() => setExporter.mutateAsync({
                            postgresServiceName: serviceName,
                            enabled: pendingEnabled,
                        })}
                        onTaskDone={handleTaskDone}
                        onSuccess={handleSuccess}
                        onClose={resetProgress}
                        onBack={resetProgress}
                    />
                </div>
            ) : (
                <div className={cls.PgMetricsRow}>
                    <div className={cls.PgStatusGroup}>
                        <StatusDot
                            status={isEnabled ? "running" : "stopped"}
                            tooltip={exporterTooltip(isEnabled)}
                        />
                        <span className={cls.PgStatusText}>
                            {obsQuery.isLoading
                                ? "Checking exporter status…"
                                : isEnabled ? "Exporter enabled (port 9187)" : "Exporter disabled"}
                        </span>
                    </div>
                    <Button size="action" variant={isEnabled ? "secondary" : "primary"} onClick={handleRequestToggle}>
                        {isEnabled ? "Disable Postgres metrics" : "Enable Postgres metrics"}
                    </Button>
                </div>
            )}
        </section>
    )
}
