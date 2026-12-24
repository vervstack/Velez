import {useState} from "react"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/pages/dms/DmsServicePage.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {AddDmsTokenMutation, DeleteDmsTokenMutation, GetDmsTokenCredentialsMutation, ListDmsTokensQuery} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DmsTokenPing from "@/pages/dms/components/DmsTokenPing/DmsTokenPing.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import type {DmsTokenMeta} from "@/app/api/velez/dms_api.pb"

interface Props { instanceName: string; engineType: string }

export default function DmsKeys({instanceName, engineType}: Props) {
    const query = ListDmsTokensQuery(instanceName, true)
    const add = AddDmsTokenMutation()
    const remove = DeleteDmsTokenMutation()
    const reveal = GetDmsTokenCredentialsMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const [token, setToken] = useState("")
    const [label, setLabel] = useState("")
    const [secrets, setSecrets] = useState<Record<string, string>>({})
    const [copied, setCopied] = useState("")
    const [error, setError] = useState("")

    function handleAdd() {
        if (!token.trim()) { setError("Token is required."); return }
        setError("")
        add.mutateAsync({instanceName, engineType, token: token.trim(), label: label.trim()})
            .then(() => { setToken(""); setLabel("") })
            .catch((err: Error) => setError(`Failed to add token: ${err.message}`))
    }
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
            message={`Delete ${item.label || item.maskedPreview || "this token"}? Its zone bindings in Velez are removed; provider DNS records are kept.`}
            confirmLabel="Delete" onConfirm={confirmDelete} onClose={CloseDialog}/>)
    }
    if (query.isLoading) return <SkeletonLoader shape="block" width="100%" height="8rem"/>
    if (query.isError) return <QueryErrorState message="Failed to load tokens." onRetry={query.refetch}/>
    return <div className={cls.Section}>
        <h2>Keys</h2>
        <table className={cls.Table}><thead><tr><th>Token</th><th>Label</th><th>Created</th><th>Actions</th></tr></thead>
            <tbody>{(query.data?.tokens || []).map(item => <tr key={item.id}>
                <td>{item.maskedPreview}{secrets[item.id || ""] && <p>{secrets[item.id || ""]}</p>}</td>
                <td>{item.label || "-"}</td><td>{item.createdAt ? new Date(item.createdAt as never).toLocaleDateString() : "-"}</td>
                <td><div className={cls.Actions}>
                    {secrets[item.id || ""] ? <>
                        <Button onClick={() => { setSecrets(current => ({...current, [item.id || ""]: ""})); setCopied("") }}>Hide</Button>
                        <Button onClick={() => { navigator.clipboard?.writeText(secrets[item.id || ""]).then(() => setCopied(item.id || "")).catch((err: Error) => setError(`Failed to copy: ${err.message}`)) }}>{copied === item.id ? "Copied" : "Copy"}</Button>
                    </> : <Button onClick={() => handleReveal(item.id || "")} disabled={reveal.isPending}>Reveal</Button>}
                    <Button variant="danger" onClick={() => handleDelete(item)}>Delete</Button>
                </div></td>
            </tr>)}</tbody>
        </table>
        <h3>Add token</h3>
        <div className={cls.Form}>
            <Input label="API token" type="password" inputValue={token} onChange={setToken}/>
            <DmsTokenPing engineType={engineType} token={token} disabled={add.isPending}/>
            <Input label="Label (optional)" inputValue={label} onChange={setLabel}/>
            <Button variant="primary" onClick={handleAdd} disabled={add.isPending}>Add token</Button>
        </div>
        {error && <p role="alert">{error}</p>}
    </div>
}
