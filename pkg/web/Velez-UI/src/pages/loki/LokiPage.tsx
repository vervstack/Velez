import {useMemo} from "react"

import type {LokiInstance} from "@/app/api/velez/loki_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {LOKI_INSTANCES_QUERY_KEY, useListLokiInstancesQuery} from "@/processes/queries/loki_aas.ts"
import LokiInstanceRow from "@/pages/loki/components/LokiInstanceRow.tsx"

const COLUMNS = ["Name", "Status", "Created"]
const COLUMNS_TEMPLATE = "1.5fr 1fr 10rem"

export default function LokiPage() {
    const query = useListLokiInstancesQuery()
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
        OpenDialog(<CreateServiceDialog initialScreen="loki"/>)
    }

    function useItems(): InstanceListData<LokiInstance> {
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
            title="Loki"
            noun="Loki instance"
            createLabel="Create Loki"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={LokiInstanceRow}
            errorMessage="Failed to load Loki instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "Loki instance", queryKey: LOKI_INSTANCES_QUERY_KEY}}
        />
    )
}
