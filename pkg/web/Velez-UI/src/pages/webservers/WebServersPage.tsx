import {useMemo} from "react"

import type {OnboardingCandidate} from "@/app/api/velez"
import type {WebServer} from "@/app/api/velez/webserver_api.pb"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import cls from "@/pages/webservers/WebServersPage.module.css"
import WebServerInstanceRow from "@/pages/webservers/components/WebServerInstanceRow/WebServerInstanceRow.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"
import {WEB_SERVERS_QUERY_KEY, useListWebServersQuery} from "@/processes/queries/webserver.ts"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"

const COLUMNS = ["", "Name", "Source"]
const COLUMNS_TEMPLATE = "1.25rem minmax(8rem, 1fr) 8rem"

function WebServerListItem({item}: {item: WebServer}) {
    return <WebServerInstanceRow instance={item} onSelect={() => undefined}/>
}

export default function WebServersPage() {
    const query = useListWebServersQuery()
    const candidatesQuery = useListOnboardingCandidatesQuery()
    const candidates = useMemo(() => (candidatesQuery.data ?? []).filter(
        (candidate) => candidate.serviceType === "webserver",
    ), [candidatesQuery.data])

    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => (query.data?.instances ?? []).filter((instance) => !isInstanceProvisioning(instance.name ?? "", tasks)),
        [query.data, tasks],
    )

    function renderCandidate(candidate: OnboardingCandidate) {
        return <div key={candidate.containerId} className={cls.CandidateRow}>
            <span>{candidate.containerName}</span>
            <Button onClick={() => openWebServerOnboardDialog({
                containerName: candidate.containerName ?? "", environment: "",
            })}>Onboard</Button>
        </div>
    }

    function renderCandidates() {
        if (candidatesQuery.isLoading) return <SkeletonLoader shape="block" height="4rem"/>
        if (candidatesQuery.isError) return <QueryErrorState message="Failed to load onboarding candidates." onRetry={() => candidatesQuery.refetch()}/>
        if (candidates.length === 0) return <div className={cls.EmptyMessage}>No onboarding candidates.</div>
        return candidates.map(renderCandidate)
    }

    function useItems(): InstanceListData<WebServer> {
        return {items, totalCount: query.data?.instances?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch}
    }

    return (
        <InstanceListPage
            title="WebServers"
            noun="webserver"
            createLabel="Create webserver"
            onCreate={() => openWebServerOnboardDialog()}
            useItems={useItems}
            getKey={(item) => item.name ?? ""}
            ItemComponent={WebServerListItem}
            errorMessage="Failed to load WebServers."
            columns={COLUMNS}
            columnsTemplate={COLUMNS_TEMPLATE}
            provisioning={{noun: "WebServer instance", queryKey: WEB_SERVERS_QUERY_KEY}}
            afterList={<section className={cls.Candidates}>
                <h2>Onboard candidates</h2>
                {renderCandidates()}
            </section>}
        />
    )
}
