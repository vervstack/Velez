import {useMemo} from "react"

import ClickhouseRow from "@/pages/clickhouse/components/ClickhouseRow.tsx"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import type {ClickhouseInstance} from "@/app/api/velez/clickhouse_api.pb"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import {
    CLICKHOUSE_NAME_PREFIX, sortClickhouseInstancesByName,
} from "@/processes/mappings/clickhouse.ts"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {CLICKHOUSE_INSTANCES_QUERY_KEY, useListClickhouseInstancesQuery} from "@/processes/queries/clickhouse.ts"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"

const COLUMNS = ["Name", "Shard / replica", "Admin / HTTP", "Environment", "Created"]
const COLUMNS_TEMPLATE = "1.2fr 1.5fr 1.2fr 8rem 8rem"

export default function ClickhousePage() {
    const {OpenDialog} = useDialog()
    const query = useListClickhouseInstancesQuery()
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => sortClickhouseInstancesByName(query.data?.instances ?? []).filter(
            (item) => !isInstanceProvisioning(item.name ?? "", tasks, CLICKHOUSE_NAME_PREFIX),
        ),
        [query.data, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="clickhouse"/>)
    }

    function useItems(): InstanceListData<ClickhouseInstance> {
        return {
            items,
            totalCount: query.data?.total ?? items.length,
            tasks,
            isLoading: query.isLoading,
            isError: query.isError,
            error: query.error,
            refetch: query.refetch,
        }
    }

    return (
        <InstanceListPage
            title="ClickHouse"
            noun="ClickHouse instance"
            createLabel="Create ClickHouse"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={ClickhouseRow}
            errorMessage="Failed to load ClickHouse instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "ClickHouse instance", queryKey: CLICKHOUSE_INSTANCES_QUERY_KEY, prefix: CLICKHOUSE_NAME_PREFIX}}
            afterList={<AvailableOnboardings serviceType="clickhouse"/>}
        />
    )
}
