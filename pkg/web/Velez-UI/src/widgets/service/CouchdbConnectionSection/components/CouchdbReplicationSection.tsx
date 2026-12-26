import cls from "@/widgets/service/CouchdbConnectionSection/components/CouchdbReplicationSection.module.css"

import {ConfirmDialog} from "@vervstack/chures"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import SetupCouchdbReplicationDialog from "@/dialogs/SetupCouchdbReplicationDialog/SetupCouchdbReplicationDialog.tsx"
import {
    DeleteCouchdbReplicationMutation,
    useCouchdbReplicationStatusQuery,
} from "@/processes/queries/couchdb.ts"

interface Props {
    serviceName: string
}

export default function CouchdbReplicationSection({serviceName}: Props) {
    const query = useCouchdbReplicationStatusQuery(serviceName)
    const remove = DeleteCouchdbReplicationMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()

    function openSetup() {
        OpenDialog(<SetupCouchdbReplicationDialog instanceName={serviceName} initial={query.data?.configured ? query.data : undefined}/>)
    }

    function confirmStop() {
        function stopReplication() {
            return remove.mutateAsync(serviceName).then(CloseDialog).catch(toaster.catchGrpc)
        }
        OpenDialog(<ConfirmDialog
            danger
            title="Stop replication?"
            message="Continuous replication rules created by Velez will be removed. Databases and documents already copied to this instance are kept."
            confirmLabel="Stop replication"
            onConfirm={stopReplication}
            onClose={CloseDialog}
        />)
    }

    function renderBody() {
        if (query.isLoading) return <SkeletonLoader shape="line" height="1rem" width="12rem"/>
        if (query.isError) return <QueryErrorState message="Could not load replication status." onRetry={query.refetch}/>

        const data = query.data
        if (!data?.configured) {
            return <>
                <span className={cls.Muted}>Not replicating. Set up a continuous pull mirror from another CouchDB instance.</span>
                <div className={cls.Actions}>
                    <Button variant="secondary" sm onClick={openSetup}>Set up replication</Button>
                </div>
            </>
        }

        return <>
            <div className={cls.Row}><span className={cls.Label}>Source</span><span className={cls.Value}>{data.sourceUrl || "—"}</span></div>
            <div className={cls.Row}>
                <span className={cls.Label}>Security data</span>
                <span className={cls.Value}>{data.replicateSecurity ? "Syncing _users and _security" : "Off"}</span>
            </div>
            <div className={cls.Row}>
                <span className={cls.Label}>Status</span>
                <span className={data.inSync ? cls.Ok : cls.Warn}>{data.inSync ? "In sync" : "Syncing / attention needed"}</span>
            </div>
            {data.lastError && <div className={cls.ErrorText}>{data.lastError}</div>}
            {(data.databases?.length ?? 0) > 0 && <div className={cls.Table}>
                <div className={cls.TableHeader}>
                    <span>Database</span><span>Source docs</span><span>Target docs</span><span>State</span>
                    {data.replicateSecurity && <span>Security</span>}
                </div>
                {(data.databases ?? []).map((db) => <div className={cls.TableRow} key={db.name}>
                    <span>{db.name}</span>
                    <span>{db.sourceDocCount ?? "0"}</span>
                    <span>{db.targetDocCount ?? "0"}</span>
                    <span>{db.replicationConfigured ? db.replicationState || "configured" : "not configured"}</span>
                    {data.replicateSecurity && <span>{db.name === "_users" ? "replicated" : db.securityInSync ? "in sync" : "differs"}</span>}
                </div>)}
            </div>}
            <div className={cls.Actions}>
                <Button variant="secondary" sm onClick={openSetup}>Update replication</Button>
                <Button variant="danger" sm onClick={confirmStop} disabled={remove.isPending}>Stop replication</Button>
            </div>
        </>
    }

    return <section className={cls.Section} aria-label="CouchDB replication">
        <div className={cls.Header}><h4 className={cls.Title}>Replication</h4></div>
        {renderBody()}
    </section>
}
