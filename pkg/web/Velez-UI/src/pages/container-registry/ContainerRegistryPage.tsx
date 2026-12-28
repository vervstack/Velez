import {useMemo} from "react"

import type {RegistryInstance} from "@/app/api/velez"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {
    REGISTRY_INSTANCES_QUERY_KEY,
    useListRegistryInstancesQuery,
} from "@/processes/queries/registry_instances.ts"
import {sortRegistryInstancesByName} from "@/processes/mappings/registry_instances.ts"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import RegistryInstanceRow from "@/pages/container-registry/components/RegistryInstanceRow/RegistryInstanceRow.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"

// Mirrors labels.RegistryaasNamePrefix in internal/domain/labels/verv_labels.go: the listed instance
// name is the service name, while the create task's entity id is the bare name the user typed.
const REGISTRY_NAME_PREFIX = "cr_"

const COLUMNS = ["", "Name", "Storage", "Created", ""]
const COLUMNS_TEMPLATE = "1.25rem 1fr 9rem 6rem 12rem"

function RegistryListItem({item}: {item: RegistryInstance}) {
    return <RegistryInstanceRow instance={item}/>
}

export default function ContainerRegistryPage() {
    const {OpenDialog} = useDialog()
    const query = useListRegistryInstancesQuery()

    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => sortRegistryInstancesByName(query.data?.instances ?? []).filter(
            (instance) => !isInstanceProvisioning(instance.name ?? "", tasks, REGISTRY_NAME_PREFIX)
        ),
        [query.data, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="registry"/>)
    }

    function useItems(): InstanceListData<RegistryInstance> {
        return {items, totalCount: query.data?.instances?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, error: query.error, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="Container Registries"
            noun="container registry"
            createLabel="Create registry"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={RegistryListItem}
            errorMessage="Failed to load container registries."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "container registry", prefix: REGISTRY_NAME_PREFIX, queryKey: REGISTRY_INSTANCES_QUERY_KEY}}
        />
    )
}
