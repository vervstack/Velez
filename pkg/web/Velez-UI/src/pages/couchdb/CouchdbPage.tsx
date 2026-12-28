import {useMemo, useState} from "react"
import {Link} from "react-router-dom"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/pages/couchdb/CouchdbPage.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {Routes} from "@/app/router/Routes.ts"
import Button from "@/components/base/Button.tsx"
import InstanceListPage, {type InstanceListData} from "@/components/service/InstanceListPage/InstanceListPage.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import S3ListSkeleton from "@/components/S3ListSkeleton/S3ListSkeleton.tsx"
import CreateCouchdbDatabaseDialog from "@/dialogs/CreateCouchdbDatabaseDialog/CreateCouchdbDatabaseDialog.tsx"
import CreateServiceDialog from "@/dialogs/CreateServiceDialog/CreateServiceDialog.tsx"
import {sortCouchdbInstancesByName} from "@/processes/mappings/couchdb.ts"
import {isInstanceProvisioning} from "@/processes/mappings/provisioning.ts"
import {formatBytes} from "@/processes/mappings/s3.ts"
import {COUCHDB_INSTANCES_QUERY_KEY, DeleteCouchdbDatabaseMutation, useListCouchdbDatabasesQuery, useListCouchdbInstancesQuery} from "@/processes/queries/couchdb.ts"
import type {CouchdbInstance} from "@/app/api/velez/couchdb_api.pb"
import AvailableOnboardings from "@/widgets/AvailableOnboardings/AvailableOnboardings.tsx"
import CouchdbCredentials from "@/widgets/CouchdbCredentials/CouchdbCredentials.tsx"

const COLUMNS = ["Name", "Status", "Created", ""]
const COLUMNS_TEMPLATE = "1fr 8rem 8rem 6rem"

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
        <div className={cls.CouchDatabases}>
        <div className={cls.CouchDatabaseRow}><strong>Name</strong><strong>Documents</strong><strong>Size</strong><strong>Owner service</strong><span/></div>
        {(query.data?.databases ?? []).map((db) => <div className={cls.CouchDatabaseRow} key={db.name}>
            <span>{db.name}</span><span>{db.docCount ?? "0"}</span><span>{formatBytes(db.diskSizeBytes)}</span><span>—</span>
            <Button sm variant="danger" onClick={() => deleteDatabase(db.name ?? "")}>Delete</Button>
        </div>)}
        {!query.data?.databases?.length && <p>No databases in this instance.</p>}
        </div>
    </div>
}

interface CouchItemProps {
    item: CouchdbInstance;
    onManage: (name: string) => void;
}

function CouchdbListItem({item, onManage}: CouchItemProps) {
    const name = item.name ?? ""
    return (
        <div className={cls.CouchInstanceRow}>
            <Link to={Routes.Service + "/" + name}>{item.displayName || name.replace(/^couchdb_/, "")}</Link>
            <span>{item.status || "-"}</span>
            <span>{item.createdAt ? new Date(item.createdAt).toLocaleDateString() : "-"}</span>
            <Button sm onClick={() => onManage(name)}>Manage</Button>
        </div>
    )
}

export default function CouchdbPage() {
    const query = useListCouchdbInstancesQuery()
    const {OpenDialog} = useDialog()
    const [selected, setSelected] = useState("")
    const [tab, setTab] = useState<"databases" | "credentials">("databases")
    const tasks = useMemo(() => query.data?.provisioning ?? [], [query.data])
    const items = useMemo(
        () => sortCouchdbInstancesByName(query.data?.instances ?? []).filter(
            (item) => !isInstanceProvisioning(item.name ?? "", tasks),
        ),
        [query.data, tasks],
    )
    function create() { OpenDialog(<CreateServiceDialog initialScreen="couchdb"/>) }
    function useItems(): InstanceListData<CouchdbInstance> {
        return {items, totalCount: query.data?.instances?.length ?? 0, tasks, isLoading: query.isLoading, isError: query.isError, refetch: query.refetch}
    }
    return <InstanceListPage
        title="CouchDB"
        noun="CouchDB instance"
        createLabel="Create couchdb"
        onCreate={create}
        useItems={useItems}
        getKey={(item) => item.name ?? ""}
        ItemComponent={CouchdbListItem}
        itemProps={{onManage: setSelected}}
        errorMessage="Failed to load CouchDB instances."
        columns={COLUMNS}
        columnsTemplate={COLUMNS_TEMPLATE}
        provisioning={{noun: "CouchDB instance", queryKey: COUCHDB_INSTANCES_QUERY_KEY}}
        afterList={<div className={cls.CouchAfterList}>
            <AvailableOnboardings serviceType="couchdb"/>
            {selected && <section><h2>{selected.replace(/^couchdb_/, "")}</h2><div className={cls.CouchTabs}><Button onClick={() => setTab("databases")}>Databases</Button><Button onClick={() => setTab("credentials")}>Credentials</Button></div>{tab === "databases" ? <Databases key={selected} name={selected}/> : <CouchdbCredentials key={selected} instanceName={selected}/>}</section>}
        </div>}
    />
}
