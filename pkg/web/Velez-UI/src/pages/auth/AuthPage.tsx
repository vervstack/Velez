import {ConfirmDialog} from "@vervstack/chures"

import type {AuthTokenInfo} from "@/processes/api/auth.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import SimpleTable from "@/components/complex/SimpleTable/SimpleTable.tsx"
import IssueTokenDialog from "@/pages/auth/IssueTokenDialog.tsx"
import {RevokeAuthTokenMutation, ListAuthTokensQuery} from "@/processes/queries/auth.ts"
import cls from "@/pages/auth/AuthPage.module.css"

function formatCreated(value?: string): string {
    if (!value) return "-"
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) return value
    return date.toLocaleString()
}

export default function AuthPage() {
    const query = ListAuthTokensQuery()
    const revoke = RevokeAuthTokenMutation()
    const {OpenDialog, CloseDialog} = useDialog()

    function handleRevoke(item: AuthTokenInfo) {
        function confirmRevoke() {
            return revoke.mutateAsync(item.id || "")
                .then(() => CloseDialog())
                .catch(() => CloseDialog())
        }
        OpenDialog(<ConfirmDialog danger title="Revoke token?"
            message={`Revoke ${item.tokenPrefix || "this token"} (${item.name || "unnamed"})? Binaries using it will immediately lose access.`}
            confirmLabel="Revoke" onConfirm={confirmRevoke} onClose={CloseDialog}/>)
    }

    const rows = (query.data?.tokens || []).map(item => {
        const count = (item.allowedMethods || []).length
        return {
            key: item.id || item.tokenPrefix || "",
            cells: [
                <code className={cls.TokenCell}>{item.tokenPrefix}…</code>,
                item.name || "-",
                `${count} RPC${count === 1 ? "" : "s"}`,
                formatCreated(item.createdAt),
            ],
            actions: [{
                label: "Revoke",
                icon: "",
                danger: true,
                onClick: () => handleRevoke(item),
            }],
        }
    })

    return <div className={cls.PageContainer}>
        <div className={cls.HeaderBlock}>
            <h1 className={cls.PageTitle}>Auth</h1>
            <p className={cls.PageHint}>
                Scoped tokens for binaries such as <code>verv</code>. Plaintext is shown once at issue;
                use <code>verv instance login</code> for a fresh token per login.
            </p>
        </div>

        {query.isLoading && <SkeletonLoader shape="block" width="100%" height="12rem"/>}
        {query.isError && <QueryErrorState message="Failed to load tokens." onRetry={() => { void query.refetch() }}/>}
        {!query.isLoading && !query.isError && (
            <SimpleTable
                columns={[
                    {label: "Token"},
                    {label: "Name"},
                    {label: "Permissions"},
                    {label: "Created"},
                ]}
                rows={rows}
                onAdd={() => OpenDialog(<IssueTokenDialog/>)}
                addLabel="Issue token"
                emptyText="No tokens issued yet."
            />
        )}
    </div>
}
