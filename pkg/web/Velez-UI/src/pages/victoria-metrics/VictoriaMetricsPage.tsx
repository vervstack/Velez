import {useMemo} from "react"

import type {VictoriaMetricsInstance} from "@/app/api/velez/victoria_metrics_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {
    VICTORIAMETRICS_INSTANCES_QUERY_KEY,
    useListVictoriaMetricsInstancesQuery,
} from "@/processes/queries/victoria_metrics_aas.ts"
import VictoriaMetricsInstanceRow from "@/pages/victoria-metrics/components/VictoriaMetricsInstanceRow.tsx"

const COLUMNS = ["Name", "Status", "Created"]
const COLUMNS_TEMPLATE = "1.5fr 1fr 10rem"

export default function VictoriaMetricsPage() {
    const query = useListVictoriaMetricsInstancesQuery()
    const {OpenDialog} = useDialog()

    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const allInstances = useMemo(() => query.data?.instances ?? [], [query.data])
    const items = useMemo(
        () => allInstances
            .filter((item) => !isInstanceProvisioning(item.name ?? "", tasks))
            .slice()
            .sort((a, b) => (a.displayName || a.name || "").localeCompare(b.displayName || b.name || "")),
        [allInstances, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="victoriaMetrics"/>)
    }

    function useItems(): InstanceListData<VictoriaMetricsInstance> {
        return {
            items,
            totalCount: query.data?.total ?? allInstances.length,
            tasks,
            isLoading: query.isLoading,
            isError: query.isError,
            error: query.error,
            refetch: query.refetch,
        }
    }

    return (
        <InstanceListPage
            title="VictoriaMetrics"
            noun="VictoriaMetrics instance"
            createLabel="Create VictoriaMetrics"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={VictoriaMetricsInstanceRow}
            errorMessage="Failed to load VictoriaMetrics instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "VictoriaMetrics instance", queryKey: VICTORIAMETRICS_INSTANCES_QUERY_KEY}}
        />
    )
}
