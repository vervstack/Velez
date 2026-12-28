import {useMemo} from "react"

import type {DindInfo} from "@/app/api/velez/dind_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {DINDS_QUERY_KEY, useListDindsQuery} from "@/processes/queries/dinds.ts"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import DindRow from "@/pages/dinds/components/DindRow/DindRow.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"

const COLUMNS = ["Name", "Address", "Sysbox", "Created", ""]
const COLUMNS_TEMPLATE = "1fr 1.5fr 6rem 6rem 5rem"

function DindListItem({item}: {item: DindInfo}) {
    return <DindRow dind={item}/>
}

export default function DindsPage() {
    const {OpenDialog} = useDialog()
    const query = useListDindsQuery()
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => [...(query.data?.dinds ?? [])]
            .sort((a, b) => (a.name ?? "").localeCompare(b.name ?? ""))
            .filter((dind) => !isInstanceProvisioning(dind.name ?? "", tasks)),
        [query.data, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="dind"/>)
    }

    function useItems(): InstanceListData<DindInfo> {
        return {items, totalCount: query.data?.dinds?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="Docker daemons"
            noun="Docker daemon"
            createLabel="Create Docker daemon"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={DindListItem}
            countLabel="daemons"
            errorMessage="Failed to load Docker daemons."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "Docker daemon", queryKey: DINDS_QUERY_KEY}}
        />
    )
}
