import {useMemo} from "react"

import type {PgInstance} from "@/app/api/velez"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {PG_INSTANCES_QUERY_KEY, useListPgInstancesQuery} from "@/processes/queries/pg_instances.ts"
import {PG_INSTANCE_NAME_PREFIX, sortPgInstancesByName} from "@/processes/mappings/pg_instances.ts"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import PgInstanceRow from "@/pages/postgres/components/PgInstanceRow/PgInstanceRow.tsx"

const COLUMNS = ["", "Name", "Database", "Created"]
const COLUMNS_TEMPLATE = "1.25rem 1fr 12rem 7rem"

function PgListItem({item}: {item: PgInstance}) {
    return <PgInstanceRow instance={item}/>
}

export default function PostgresPage() {
    const {OpenDialog} = useDialog()
    const query = useListPgInstancesQuery()
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => sortPgInstancesByName(query.data?.instances ?? []).filter(
            (instance) => !isInstanceProvisioning(instance.name ?? "", tasks, PG_INSTANCE_NAME_PREFIX)
        ),
        [query.data, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="postgres"/>)
    }

    function useItems(): InstanceListData<PgInstance> {
        return {items, totalCount: query.data?.instances?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, error: query.error, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="Postgres"
            noun="database"
            createLabel="Create postgres"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={PgListItem}
            errorMessage="Failed to load Postgres instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "database", queryKey: PG_INSTANCES_QUERY_KEY, prefix: PG_INSTANCE_NAME_PREFIX}}
        />
    )
}
