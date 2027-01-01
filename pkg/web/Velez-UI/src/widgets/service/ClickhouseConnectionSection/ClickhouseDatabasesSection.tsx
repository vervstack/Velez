import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/widgets/service/ClickhouseConnectionSection/ClickhouseDatabasesSection.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import CreateClickhouseDatabaseDialog from "@/dialogs/CreateClickhouseDatabaseDialog/CreateClickhouseDatabaseDialog.tsx"
import {DeleteClickhouseDatabaseMutation, useListClickhouseDatabasesQuery} from "@/processes/queries/clickhouse.ts"
import {formatBytes} from "@/processes/mappings/s3.ts"

interface Props {
    serviceName: string
}

export default function ClickhouseDatabasesSection({serviceName}: Props) {
    const query = useListClickhouseDatabasesQuery(serviceName)
    const remove = DeleteClickhouseDatabaseMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()

    function handleCreate() {
        OpenDialog(<CreateClickhouseDatabaseDialog instanceName={serviceName}/>)
    }

    function handleDelete(databaseName: string) {
        function confirm() {
            return remove.mutateAsync({instanceName: serviceName, name: databaseName})
                .then(CloseDialog)
                .catch(toaster.catchGrpc)
        }

        OpenDialog(
            <ConfirmDialog
                danger
                title="Delete database?"
                message={
                    `Database ${databaseName} and all its data will be permanently deleted. Cannot be undone.`
                }
                confirmLabel="Delete"
                onConfirm={confirm}
                onClose={CloseDialog}
            />,
        )
    }

    function renderBody() {
        if (query.isLoading) return <SkeletonLoader shape="block" height="6rem"/>
        if (query.isError) {
            return <QueryErrorState message="Failed to load ClickHouse databases." onRetry={() => query.refetch()}/>
        }

        const databases = query.data?.databases ?? []
        return (
            <div className={cls.TableWrapper}>
                <div className={cls.HeaderRow}>
                    <strong>Name</strong><strong>Engine</strong><strong>Size</strong><span/>
                </div>
                {databases.map((db) => (
                    <div key={db.name} className={cls.DbRow}>
                        <span>{db.name}</span>
                        <span>{db.engine || "Atomic"}</span>
                        <span>{formatBytes(db.sizeBytes)}</span>
                        <Button sm variant="danger" onClick={() => handleDelete(db.name ?? "")}>Delete</Button>
                    </div>
                ))}
                {databases.length === 0 && <p className={cls.EmptyText}>No user databases in this instance.</p>}
            </div>
        )
    }

    return (
        <section className={cls.ClickhouseDatabasesSectionContainer}>
            <div className={cls.Header}>
                <h3 className={cls.Title}>Databases</h3>
                <Button size="action" onClick={handleCreate}>Create database</Button>
            </div>
            {renderBody()}
        </section>
    )
}
