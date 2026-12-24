import {useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import type {DmsTokenMeta} from "@/app/api/velez/dms_api.pb"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import SimpleTable from "@/components/complex/SimpleTable/SimpleTable.tsx"
import type {MenuAction} from "@/components/complex/ThreeDotMenu/ThreeDotMenu.tsx"
import AddDmsTokenDialog from "@/pages/dms/components/AddDmsTokenDialog/AddDmsTokenDialog.tsx"
import {DeleteDmsTokenMutation, GetDmsTokenCredentialsMutation, ListDmsTokensQuery} from "@/processes/queries/dms.ts"

interface Props { instanceName: string; engineType: string }

export default function DmsKeys({instanceName, engineType}: Props) {
    const query = ListDmsTokensQuery(instanceName, true)
    const remove = DeleteDmsTokenMutation()
    const reveal = GetDmsTokenCredentialsMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const [secrets, setSecrets] = useState<Record<string, string>>({})
    const [copied, setCopied] = useState("")
    const [error, setError] = useState("")

    function handleReveal(id: string) {
        setError("")
        reveal.mutateAsync({instanceName, tokenId: id})
            .then(result => setSecrets(current => ({...current, [id]: result.token || ""})))
            .catch((err: Error) => setError(`Failed to reveal token: ${err.message}`))
    }

    function handleDelete(item: DmsTokenMeta) {
        function confirmDelete() {
            return remove.mutateAsync({instanceName, tokenId: item.id}).then(() => {
                setSecrets(current => { const next = {...current}; delete next[item.id || ""]; return next })
                CloseDialog()
            }).catch((err: Error) => { CloseDialog(); setError(`Failed to delete token: ${err.message}`) })
        }
        OpenDialog(<ConfirmDialog danger title="Delete token?"
            message={`Delete ${item.maskedPreview || "this token"}? Its zone bindings in Velez are removed; provider DNS records are kept.`}
            confirmLabel="Delete" onConfirm={confirmDelete} onClose={CloseDialog}/>)
    }

    if (query.isLoading) return <SkeletonLoader shape="block" width="100%" height="8rem"/>
    if (query.isError) return <QueryErrorState message="Failed to load tokens." onRetry={query.refetch}/>

    const rows = (query.data?.tokens || []).map(item => {
        const id = item.id || ""
        const secret = secrets[id]
        const actions: MenuAction[] = secret ? [
            {label: copied === item.id ? "Copied" : "Copy", icon: "", onClick: () => {
                navigator.clipboard?.writeText(secret).then(() => setCopied(id))
                    .catch((err: Error) => setError(`Failed to copy: ${err.message}`))
            }},
            {label: "Hide", icon: "", onClick: () => {
                setSecrets(current => ({...current, [id]: ""}))
                setCopied("")
            }},
        ] : [{label: "Reveal", icon: "", disabled: reveal.isPending, onClick: () => handleReveal(id)}]
        actions.push({label: "Delete", icon: "", danger: true, onClick: () => handleDelete(item)})
        return {
            key: id,
            cells: [<>{item.maskedPreview}{secret && <div>{secret}</div>}</>,
                item.createdAt ? new Date(item.createdAt as never).toLocaleDateString() : "-"],
            actions,
        }
    })

    return <div style={{display: "flex", flexDirection: "column", gap: "1rem"}}>
        {error && <p role="alert">{error}</p>}
        <SimpleTable columns={[{label: "Token"}, {label: "Created"}]} rows={rows}
            onAdd={() => OpenDialog(<AddDmsTokenDialog instanceName={instanceName} engineType={engineType}/>)}
            addLabel="Add token" emptyText="No tokens yet."/>
    </div>
}
