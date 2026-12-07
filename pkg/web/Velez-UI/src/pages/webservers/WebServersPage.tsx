import {useMemo} from "react"

import type {OnboardingCandidate} from "@/app/api/velez"
import type {ProvisioningTask} from "@/app/api/velez/velez_common.pb"
import type {WebServer} from "@/app/api/velez/webserver_api.pb"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import InstanceCount from "@/components/InstanceCount/InstanceCount.tsx"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import cls from "@/pages/webservers/WebServersPage.module.css"
import WebServerInstanceRow from "@/pages/webservers/components/WebServerInstanceRow/WebServerInstanceRow.tsx"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {useListOnboardingCandidatesQuery} from "@/processes/queries/services.ts"
import {WEB_SERVERS_QUERY_KEY, useListWebServersQuery} from "@/processes/queries/webserver.ts"
import ProvisioningRow from "@/widgets/ProvisioningRow/ProvisioningRow.tsx"

const COLUMNS = ["", "Name", "Environment", "HTTP", "HTTPS", "Source"]

function renderColumnHeader(label: string, i: number) {
    return <span key={i} className={cls.HeaderCell}>{label}</span>
}

export default function WebServersPage() {
    const instancesQuery = useListWebServersQuery()
    const candidatesQuery = useListOnboardingCandidatesQuery()
    const candidates = useMemo(() => (candidatesQuery.data ?? []).filter(
        (candidate) => candidate.serviceType === "webserver",
    ), [candidatesQuery.data])

    function renderCandidate(candidate: OnboardingCandidate) {
        return <div key={candidate.containerId} className={cls.CandidateRow}>
            <span>{candidate.containerName}</span>
            <Button onClick={() => openWebServerOnboardDialog({
                containerName: candidate.containerName ?? "", environment: candidate.environment ?? "",
            })}>Onboard</Button>
        </div>
    }

    function renderCandidates() {
        if (candidatesQuery.isLoading) return <SkeletonLoader shape="block" height="4rem"/>
        if (candidatesQuery.isError) return <QueryErrorState message="Failed to load onboarding candidates." onRetry={() => candidatesQuery.refetch()}/>
        if (candidates.length === 0) return <div className={cls.EmptyMessage}>No onboarding candidates.</div>
        return candidates.map(renderCandidate)
    }

    const instances = useMemo(() => instancesQuery.data?.instances ?? [], [instancesQuery.data])
    const tasks = useMemo(() => instancesQuery.data?.provisioning ?? [], [instancesQuery.data])
    const visibleInstances = useMemo(
        () => instances.filter((instance) => !isInstanceProvisioning(instance.name ?? "", tasks)),
        [instances, tasks],
    )

    function renderProvisioningRow(task: ProvisioningTask) {
        return <ProvisioningRow key={task.taskId} task={task} noun="WebServer instance"
                                queryKey={WEB_SERVERS_QUERY_KEY}/>
    }

    function renderInstance(instance: WebServer) {
        return <WebServerInstanceRow key={instance.name} instance={instance} onSelect={() => undefined}/>
    }

    function renderContent() {
        if (instancesQuery.isLoading) return <SkeletonLoader shape="block" height="8rem"/>
        if (instancesQuery.isError) {
            return <QueryErrorState message="Failed to load WebServers." onRetry={() => instancesQuery.refetch()}/>
        }
        if (instances.length === 0 && tasks.length === 0) {
            return <div className={cls.EmptyMessage}>No WebServers on this node.</div>
        }
        return (
            <div className={cls.Table}>
                <div className={cls.TableHeader}>
                    {COLUMNS.map(renderColumnHeader)}
                </div>
                {tasks.map(renderProvisioningRow)}
                {visibleInstances.map(renderInstance)}
            </div>
        )
    }

    return (
        <div className={cls.WebServersPageContainer}>
            <div className={cls.Toolbar}>
                <h1 className={cls.PageTitle}>WebServers</h1>
                <InstanceCount count={instances.length} label="instances" isLoading={instancesQuery.isLoading}/>
                <div className={cls.ToolbarRight}>
                    <Button variant="primary" onClick={() => openWebServerOnboardDialog()}>
                        Onboard WebServer
                    </Button>
                </div>
            </div>
            {renderContent()}
            <section className={cls.Candidates}>
                <h2>Onboard candidates</h2>
                {renderCandidates()}
            </section>
        </div>
    )
}
