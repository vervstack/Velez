import {useMemo} from "react"

import type {Runner} from "@/app/api/velez"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {RUNNERS_QUERY_KEY, useListRunnersQuery} from "@/processes/queries/runners.ts"
import {isRunnerProvisioning} from "@/processes/mappings/runnerDisplay.ts"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import RunnerRow from "@/pages/runners/components/RunnerRow/RunnerRow.tsx"

const COLUMNS = ["", "", "Name", "Provider", "Scope", "Target", "Status", "Created", ""]
const COLUMNS_TEMPLATE = "1.25rem 1rem 1fr 6rem 6rem 8rem 6rem 6rem 5rem"

function RunnerListItem({item}: {item: Runner}) {
    return <RunnerRow runner={item}/>
}

export default function RunnersPage() {
    const {OpenDialog} = useDialog()
    const query = useListRunnersQuery()
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => [...(query.data?.runners ?? [])]
            .sort((a, b) => (a.name ?? "").localeCompare(b.name ?? ""))
            .filter((runner) => !isRunnerProvisioning(runner.name ?? "", tasks)),
        [query.data, tasks],
    )

    function handleCreate() {
        OpenDialog(<CreateServiceDialog initialScreen="githubRunner"/>)
    }

    function useItems(): InstanceListData<Runner> {
        return {items, totalCount: query.data?.runners?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, error: query.error, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="Runners"
            noun="runner"
            createLabel="Create runner"
            onCreate={handleCreate}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={RunnerListItem}
            countLabel="runners"
            errorMessage="Failed to load runners."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "runner", queryKey: RUNNERS_QUERY_KEY}}
        />
    )
}
