import {useState} from "react"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import PermissionMatrix from "@/pages/auth/PermissionMatrix.tsx"
import {AuthCatalogQuery, IssueAuthTokenMutation} from "@/processes/queries/auth.ts"
import cls from "@/pages/auth/AuthPage.module.css"

export default function IssueTokenDialog() {
    const {CloseDialog} = useDialog()
    const catalog = AuthCatalogQuery(true)
    const issue = IssueAuthTokenMutation()

    const [name, setName] = useState("")
    const [selected, setSelected] = useState<string[]>([])
    const [error, setError] = useState("")
    const [issuedToken, setIssuedToken] = useState("")
    const [copied, setCopied] = useState(false)

    function handleIssue() {
        const trimmed = name.trim()
        if (!trimmed) {
            setError("Token name is required.")
            return
        }
        if (selected.length === 0) {
            setError("Select at least one RPC permission.")
            return
        }
        setError("")
        issue.mutateAsync({name: trimmed, allowedMethods: selected})
            .then(result => setIssuedToken(result.token || ""))
            .catch((err: Error) => setError(`Failed to issue token: ${err.message}`))
    }

    function handleCopy() {
        if (!navigator.clipboard || !issuedToken) return
        navigator.clipboard.writeText(issuedToken).then(() => setCopied(true))
            .catch(() => setCopied(false))
    }

    if (issuedToken) {
        return <div role="dialog" aria-label="Token issued" className={cls.DialogWidth}>
            <DialogShell title="Token issued" onClose={CloseDialog}>
                <div className={cls.TokenReveal}>
                    <p className={cls.WarningText}>
                        Copy this token now. For security it is stored only as a hash and cannot be shown again.
                    </p>
                    <code className={cls.TokenValue} data-testid="issued-token-value">{issuedToken}</code>
                    <div className={cls.ButtonRow}>
                        <Button variant="primary" size="action" onClick={handleCopy}>{copied ? "Copied" : "Copy token"}</Button>
                        <Button variant="ghost" size="action" onClick={CloseDialog}>Done</Button>
                    </div>
                </div>
            </DialogShell>
        </div>
    }

    return <div role="dialog" aria-label="Issue token" className={cls.DialogWidth}>
        <DialogShell title="Issue token" onClose={CloseDialog}>
            <div className={cls.DialogBody}>
                <Input label="Token / binary name" placeholder="e.g. verv-prod-laptop"
                    inputValue={name} onChange={(v) => { setName(v); setError("") }} disabled={issue.isPending}/>

                <PermissionMatrix groups={catalog.data?.groups || []} isLoading={catalog.isLoading}
                    isError={catalog.isError} selected={selected} onChangeSelected={setSelected}/>

                {error && <p role="alert" className={cls.ErrorText}>{error}</p>}

                <div className={cls.FooterActions}>
                    <Button variant="ghost" size="action" onClick={CloseDialog} disabled={issue.isPending}>Cancel</Button>
                    <Button variant="primary" size="action" disabled={issue.isPending || !name.trim() || selected.length === 0}
                        onClick={handleIssue}>
                        {issue.isPending ? "Issuing…" : "Issue token"}
                    </Button>
                </div>
            </div>
        </DialogShell>
    </div>
}
