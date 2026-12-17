import {useMemo, useState} from "react"
import {Link} from "react-router-dom"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/pages/couchdb/CouchdbPage.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {Routes} from "@/app/router/Routes.ts"
import Button from "@/components/base/Button.tsx"
import InstanceCount from "@/components/InstanceCount/InstanceCount.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import S3ListSkeleton from "@/components/S3ListSkeleton/S3ListSkeleton.tsx"
import CreateCouchdbDatabaseDialog from "@/dialogs/CreateCouchdbDatabaseDialog/CreateCouchdbDatabaseDialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import {sortCouchdbInstancesByName} from "@/processes/mappings/couchdb.ts"
import {formatPortMapping} from "@/processes/mappings/ports.ts"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {formatBytes} from "@/processes/mappings/s3.ts"
import {COUCHDB_INSTANCES_QUERY_KEY, DeleteCouchdbDatabaseMutation, useListCouchdbDatabasesQuery, useListCouchdbInstancesQuery} from "@/processes/queries/couchdb.ts"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import CouchdbCredentials from "@/widgets/CouchdbCredentials/CouchdbCredentials.tsx"
import ProvisioningRow from "@/widgets/ProvisioningRow/ProvisioningRow.tsx"

function Databases({name}: {name: string}) {
    const query = useListCouchdbDatabasesQuery(name)
    const remove = DeleteCouchdbDatabaseMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()
    function deleteDatabase(database: string) {
        function confirm() {
            return remove.mutateAsync({instanceName: name, name: database}).then(CloseDialog).catch(toaster.catchGrpc)
        }
        OpenDialog(<ConfirmDialog danger title="Delete database?" message={`${database} and all its data will be permanently deleted.`} confirmLabel="Delete" onConfirm={confirm} onClose={CloseDialog}/> )
    }
    if (query.isLoading) return <S3ListSkeleton/>
    if (query.isError) return <QueryErrorState message="Failed to load databases." onRetry={() => query.refetch()}/>
    return <div>
        <Button variant="primary" onClick={() => OpenDialog(<CreateCouchdbDatabaseDialog instanceName={name}/>)}>Create database</Button>
        <div className={cls.Databases}>
        <div className={cls.DatabaseRow}><strong>Name</strong><strong>Documents</strong><strong>Size</strong><strong>Owner service</strong><span/></div>
        {(query.data?.databases ?? []).map((db) => <div className={cls.DatabaseRow} key={db.name}>
            <span>{db.name}</span><span>{db.docCount ?? "0"}</span><span>{formatBytes(db.diskSizeBytes)}</span><span>—</span>
            <Button sm variant="danger" onClick={() => deleteDatabase(db.name ?? "")}>Delete</Button>
        </div>)}
        {!query.data?.databases?.length && <p>No databases in this instance.</p>}
        </div>
    </div>
}

export default function CouchdbPage() {
    const query = useListCouchdbInstancesQuery()
    const {OpenDialog} = useDialog()
    const [selected, setSelected] = useState("")
    const [tab, setTab] = useState<"databases" | "credentials">("databases")
    const instances = useMemo(() => sortCouchdbInstancesByName(query.data?.instances ?? []), [query.data])
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    function create() { OpenDialog(<CreateServiceDialog initialScreen="couchdb"/>) }
    return <div className={cls.CouchdbPageContainer}>
        <div className={cls.Toolbar}><h1>CouchDB</h1><InstanceCount count={instances.length} label="instances" isLoading={query.isLoading}/><Button variant="primary" onClick={create}>Create couchdb</Button></div>
        {query.isLoading ? <S3ListSkeleton/> : query.isError ? <QueryErrorState message="Failed to load CouchDB instances." onRetry={() => query.refetch()}/> : instances.length === 0 && tasks.length === 0 ? <div><p>Run a managed CouchDB document database.</p><Button variant="primary" onClick={create}>Create couchdb</Button></div> : <div className={cls.Table}>
            <div className={cls.Row}><strong>Name</strong><strong>Environment</strong><strong>Port</strong><strong>Admin user</strong><strong>Created</strong><span/></div>
            {tasks.map((task) => <ProvisioningRow key={task.taskId} task={task} noun="CouchDB instance" queryKey={COUCHDB_INSTANCES_QUERY_KEY}/>)}
            {instances.filter((item) => !isInstanceProvisioning(item.name ?? "", tasks)).map((item) => <div className={cls.Row} key={item.name}>
                <Link to={Routes.Service + "/" + item.name}>{item.displayName || item.name?.replace(/^couchdb_/, "")}</Link><span>{item.environment || "-"}</span><span>{formatPortMapping(item.port, item.exposedPort)}</span><span>{item.adminUsername || "-"}</span><span>{item.createdAt ? new Date(item.createdAt).toLocaleDateString() : "-"}</span><Button sm onClick={() => setSelected(item.name ?? "")}>Manage</Button>
            </div>)}
        </div>}
        <AvailableOnboardings serviceType="couchdb"/>
        {selected && <section><h2>{selected.replace(/^couchdb_/, "")}</h2><div className={cls.Tabs}><Button onClick={() => setTab("databases")}>Databases</Button><Button onClick={() => setTab("credentials")}>Credentials</Button></div>{tab === "databases" ? <Databases key={selected} name={selected}/> : <CouchdbCredentials key={selected} instanceName={selected}/>}</section>}
    </div>
}
