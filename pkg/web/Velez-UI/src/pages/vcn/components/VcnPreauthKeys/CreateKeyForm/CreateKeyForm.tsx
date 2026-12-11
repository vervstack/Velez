import {type FormEvent, useState} from "react"
import {Button, Checkbox, Input} from "@vervstack/chures"

import cls from "@/pages/vcn/components/VcnManagement.module.css"
import InfoMark from "@/components/base/InfoMark.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {useCreateVcnPreauthKeyMutation, useReloadVcnPreauthKeys} from "@/processes/queries/vcn.ts"
import {copyText} from "@/processes/clipboard.ts"

const MaxExpirationSeconds = 4294967295

interface Props {
    networkId: string
    namespaceId: string
}

export default function CreateKeyForm({networkId, namespaceId}: Props) {
    const [isReusable, setIsReusable] = useState(false)
    const [isEphemeral, setIsEphemeral] = useState(false)
    const [expiration, setExpiration] = useState("")
    const [expirationError, setExpirationError] = useState("")
    const [copyStatus, setCopyStatus] = useState("")
    const createKey = useCreateVcnPreauthKeyMutation(networkId, namespaceId)
    const reloadKeys = useReloadVcnPreauthKeys(networkId, namespaceId)
    const secret = createKey.data?.key
    const isFormDisabled = createKey.isPending || !!secret

    function handleExpirationChange(value: string) {
        setExpiration(value)
        setExpirationError("")
    }

    function handleCreate(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        if (isFormDisabled) return

        const value = expiration.trim()
        if (!value) {
            createKey.mutate({reusable: isReusable, ephemeral: isEphemeral})
            return
        }

        const expirationSeconds = Number(value)
        if (!/^\d+$/.test(value) || expirationSeconds < 1 || expirationSeconds > MaxExpirationSeconds) {
            setExpirationError("Enter a whole number from 1 to 4,294,967,295.")
            return
        }

        createKey.mutate({reusable: isReusable, ephemeral: isEphemeral, expirationSeconds})
    }

    function handleCopy() {
        if (!secret) return

        void copyText(secret).then(function handleCopied(isCopied) {
            setCopyStatus(isCopied
                ? "Preauth key copied."
                : "Clipboard unavailable. Select the key to copy it.")
        })
    }

    function handleClose() {
        setCopyStatus("")
        createKey.reset()
    }

    function handleRetry() {
        createKey.reset()
        void reloadKeys()
    }

    function renderSecret() {
        if (!secret) return null

        return (
            <div className={cls.Secret}>
                <p className={cls.Hint} role="status">Copy this preauth key now. It will only be shown once.</p>
                <code className={cls.SecretValue}>{secret}</code>
                <div className={cls.ActionsWrapper}>
                    <Button type="button" onClick={handleCopy}>Copy key</Button>
                    <Button type="button" variant="ghost" onClick={handleClose}>Close</Button>
                </div>
                {copyStatus && <p className={cls.Hint} role="status">{copyStatus}</p>}
            </div>
        )
    }

    function renderForm() {
        return (
            <form className={cls.FormWrapper} onSubmit={handleCreate} aria-label="Create preauth key">
                <Input
                    label="Expires in (seconds)"
                    aria-label="Expires in (seconds)"
                    placeholder="Default is 1 hour"
                    inputMode="numeric"
                    value={expiration}
                    setValue={handleExpirationChange}
                    error={expirationError}
                    disabled={isFormDisabled}
                />
                <div className={cls.ActionsWrapper}><Checkbox label="Reusable" checked={isReusable} onChange={setIsReusable} disabled={isFormDisabled}/><InfoMark tooltip="One key can register multiple nodes. Example: a provisioning script rolling out the same server image to many machines. Off = single use."/></div>
                <div className={cls.ActionsWrapper}><Checkbox label="Ephemeral" checked={isEphemeral} onChange={setIsEphemeral} disabled={isFormDisabled}/><InfoMark tooltip="Key is deleted right after a node logs in for the first time. Use for throwaway nodes that should not rejoin. Off = key stays until it expires."/></div>
                <Button type="submit" variant="primary" disabled={isFormDisabled}>Create key</Button>
            </form>
        )
    }

    return (
        <div className={cls.SectionContainer}>
            {renderForm()}
            {createKey.isError && (
                <QueryErrorState
                    message={createKey.error.message || "Failed to create a preauth key."}
                    onRetry={handleRetry}
                />
            )}
            {renderSecret()}
        </div>
    )
}
