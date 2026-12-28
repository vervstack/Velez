import {useMemo, useState} from "react"

import type {S3Instance} from "@/app/api/velez/s3_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {sortS3InstancesByName} from "@/processes/mappings/s3.ts"
import {S3_INSTANCES_QUERY_KEY, useListS3InstancesQuery} from "@/processes/queries/s3.ts"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import S3InstanceDetail from "@/pages/s3/components/S3InstanceDetail/S3InstanceDetail.tsx"
import S3InstanceRow from "@/pages/s3/components/S3InstanceRow/S3InstanceRow.tsx"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"

const COLUMNS = ["", "Name", "Web UI", "Region", ""]
const COLUMNS_TEMPLATE = "1.25rem 1fr 6rem 6rem 11rem"

interface S3ItemProps {
    item: S3Instance;
    selectedName: string;
    onSelect: (name: string) => void;
}

function S3ListItem({item, selectedName, onSelect}: S3ItemProps) {
    return (
        <S3InstanceRow
            instance={item}
            isSelected={item.name === selectedName}
            onSelect={onSelect}
        />
    )
}

export default function S3Page() {
    const [selectedName, setSelectedName] = useState("")
    const {OpenDialog} = useDialog()
    const query = useListS3InstancesQuery()

    const items = useMemo(() => {
        const tasks = query.data?.provisioning ?? []
        return sortS3InstancesByName(query.data?.instances ?? []).filter(
            (instance) => !isInstanceProvisioning(instance.name ?? "", tasks),
        )
    }, [query.data])
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const allInstances = useMemo(() => query.data?.instances ?? [], [query.data])
    const selectedInstance = useMemo(
        () => allInstances.find((instance) => instance.name === selectedName),
        [allInstances, selectedName],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="s3"/>)
    }

    function useItems(): InstanceListData<S3Instance> {
        return {items, totalCount: allInstances.length, tasks, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="S3 storage"
            noun="S3 instance"
            createLabel="Create s3"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={S3ListItem}
            itemProps={{selectedName, onSelect: setSelectedName}}
            errorMessage="Failed to load S3 instances."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "S3 instance", queryKey: S3_INSTANCES_QUERY_KEY}}
            beforeList={<AvailableOnboardings serviceType="s3"/>}
            afterList={selectedInstance ? <S3InstanceDetail instanceName={selectedInstance.name ?? ""}/> : undefined}
        />
    )
}
