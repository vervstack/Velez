import {useState} from "react"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import DmsTokenPing from "@/pages/dms/components/DmsTokenPing/DmsTokenPing.tsx"
import {AddDmsTokenMutation} from "@/processes/queries/dms.ts"

interface Props { instanceName: string; engineType: string }

export default function AddDmsTokenDialog({instanceName, engineType}: Props) {
    const {CloseDialog} = useDialog()
    const add = AddDmsTokenMutation()
    const [token, setToken] = useState("")
    const [tokenError, setTokenError] = useState("")
    const [error, setError] = useState("")

    function handleTokenChange(value: string) {
        setToken(value)
        setTokenError("")
    }

    function handleAdd() {
        const trimmedToken = token.trim()
        if (!trimmedToken) {
            setTokenError("Token is required.")
            return
        }
        setError("")
        add.mutateAsync({instanceName, engineType, token: trimmedToken, label: ""})
            .then(() => CloseDialog())
            .catch((err: Error) => setError(`Failed to add token: ${err.message}`))
    }

    return <div role="dialog" aria-label="Add token" style={{width: "32rem", maxWidth: "90vw"}}>
        <DialogShell title="Add token" onClose={CloseDialog}>
            <Input label={engineType === "cloudflare" ? "Cloudflare API Token" : "API token"}
                type="password" inputValue={token} onChange={handleTokenChange} error={tokenError} disabled={add.isPending}/>
            <DmsTokenPing engineType={engineType} token={token} disabled={add.isPending}/>
            {error && <p role="alert">{error}</p>}
            <Button variant="primary" disabled={add.isPending} onClick={handleAdd}>Add token</Button>
        </DialogShell>
    </div>
}
