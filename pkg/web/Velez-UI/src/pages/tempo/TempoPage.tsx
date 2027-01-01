import {useMemo} from "react"

import type {TempoInstance} from "@/app/api/velez/tempo_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {TEMPO_INSTANCES_QUERY_KEY, useListTempoInstancesQuery} from "@/processes/queries/tempo_aas.ts"
import TempoInstanceRow from "@/pages/tempo/components/TempoInstanceRow.tsx"

const COLUMNS = ["Name", "Status", "Created"]
const COLUMNS_TEMPLATE = "1.5fr 1fr 10rem"

export default function TempoPage() {
    const query = useListTempoInstancesQuery()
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
        OpenDialog(<CreateServiceDialog initialScreen="tempo"/>)
    }

    function useItems(): InstanceListData<TempoInstance> {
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
            title="Tempo"
            noun="Tempo instance"
            createLabel="Create Tempo"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={TempoInstanceRow}
            errorMessage="Failed to load Tempo instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "Tempo instance", queryKey: TEMPO_INSTANCES_QUERY_KEY}}
        />
    )
}
