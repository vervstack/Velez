import {useMemo} from "react"

import type {RedisInstance} from "@/app/api/velez/redis_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {REDIS_INSTANCES_QUERY_KEY, useListRedisInstancesQuery} from "@/processes/queries/redis.ts"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import RedisInstanceRow from "@/pages/redis/components/RedisInstanceRow.tsx"

const COLUMNS = ["Name", "Environment", "Summary", "Created"]
const COLUMNS_TEMPLATE = "1fr 8rem 1.4fr 8rem"

export default function RedisPage() {
    const query = useListRedisInstancesQuery()
    const {OpenDialog} = useDialog()

    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => (query.data?.instances ?? [])
            .filter((item) => !isInstanceProvisioning(item.name ?? "", tasks))
            .slice()
            .sort((a, b) => (a.displayName ?? a.name ?? "").localeCompare(b.displayName ?? b.name ?? "")),
        [query.data, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="redis"/>)
    }

    function useItems(): InstanceListData<RedisInstance> {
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
            title="Redis"
            noun="Redis instance"
            createLabel="Create Redis"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={RedisInstanceRow}
            errorMessage="Failed to load Redis instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "Redis instance", queryKey: REDIS_INSTANCES_QUERY_KEY}}
            afterList={<AvailableOnboardings serviceType="redis"/>}
        />
    )
}
