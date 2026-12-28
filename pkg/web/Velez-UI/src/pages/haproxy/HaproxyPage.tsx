import {useMemo, useState} from "react"

import type {HaproxyInstance} from "@/app/api/velez/haproxy_api.pb"
import {openCreateHaproxyInstanceDialog} from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyInstanceDialog.tsx"
import HaproxyInstanceDetail from "@/pages/haproxy/components/HaproxyInstanceDetail/HaproxyInstanceDetail.tsx"
import HaproxyInstanceRow from "@/pages/haproxy/components/HaproxyInstanceRow/HaproxyInstanceRow.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {HAPROXY_INSTANCES_QUERY_KEY, useListHaproxyInstancesQuery} from "@/processes/queries/haproxy.ts"

const COLUMNS = ["Status", "Name", "Type / Master", "Actions"]
const COLUMNS_TEMPLATE = "3.5rem minmax(8rem, 1fr) minmax(8rem, 1fr) 10rem"

interface HaproxyItemProps {
    item: HaproxyInstance;
    selectedName: string;
    onSelect: (name: string) => void;
}

function HaproxyListItem({item, selectedName, onSelect}: HaproxyItemProps) {
    return (
        <HaproxyInstanceRow
            instance={item}
            onSelect={onSelect}
            isSelected={item.name === selectedName}
        />
    )
}

export default function HaproxyPage() {
    const [selectedName, setSelectedName] = useState("")
    const query = useListHaproxyInstancesQuery()
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => (query.data?.instances ?? []).filter((instance) => !isInstanceProvisioning(instance.name ?? "", tasks)),
        [query.data, tasks],
    )
    const selectedInstance = useMemo(
        () => items.find((instance) => instance.name === selectedName),
        [items, selectedName],
    )

    function useItems(): InstanceListData<HaproxyInstance> {
        return {items, totalCount: query.data?.instances?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="HAProxy"
            noun="HAProxy instance"
            createLabel="Create HAProxy"
            onCreate={openCreateHaproxyInstanceDialog}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={HaproxyListItem}
            itemProps={{selectedName, onSelect: setSelectedName}}
            errorMessage="Failed to load HAProxy instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "HAProxy instance", queryKey: HAPROXY_INSTANCES_QUERY_KEY}}
            afterList={selectedInstance ? <HaproxyInstanceDetail key={selectedInstance.name} instance={selectedInstance}/> : undefined}
        />
    )
}
