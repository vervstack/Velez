import {useMemo} from "react"

import type {GrafanaInstance} from "@/app/api/velez/grafana_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {GRAFANA_INSTANCES_QUERY_KEY, useListGrafanaInstancesQuery} from "@/processes/queries/grafana_aas.ts"
import GrafanaInstanceRow from "@/pages/grafana/components/GrafanaInstanceRow.tsx"

const COLUMNS = ["Name", "Status", "Created"]
const COLUMNS_TEMPLATE = "1.5fr 1fr 10rem"

export default function GrafanaPage() {
    const query = useListGrafanaInstancesQuery()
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
        OpenDialog(<CreateServiceDialog initialScreen="grafana"/>)
    }

    function useItems(): InstanceListData<GrafanaInstance> {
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
            title="Grafana"
            noun="Grafana instance"
            createLabel="Create Grafana"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={GrafanaInstanceRow}
            errorMessage="Failed to load Grafana instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "Grafana instance", queryKey: GRAFANA_INSTANCES_QUERY_KEY}}
        />
    )
}
