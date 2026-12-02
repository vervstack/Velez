import {type FormEvent, useState} from "react"
import {Button, Input} from "@vervstack/chures"

import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import cls from "@/pages/vcn/components/VcnManagement.module.css"
import {confirmVcnAction} from "@/pages/vcn/processes/confirmVcnAction.tsx"
import {useExpireVcnPreauthKeyMutation, useReloadVcnPreauthKeys} from "@/processes/queries/vcn.ts"

interface Props {
    networkId: string
    namespaceId: string
}

export default function ExpireKeyForm({networkId, namespaceId}: Props) {
    const [secret, setSecret] = useState("")
    const [secretError, setSecretError] = useState("")
    const [expiryError, setExpiryError] = useState("")
    const expireKey = useExpireVcnPreauthKeyMutation(networkId, namespaceId)
    const reloadKeys = useReloadVcnPreauthKeys(networkId, namespaceId)

    function handleSecretChange(value: string) {
        setSecret(value)
        setSecretError("")
        setExpiryError("")
    }

    function handleExpire(event: FormEvent<HTMLFormElement>) {
        event.preventDefault()
        if (expireKey.isPending) return

        const key = secret.trim()
        if (!key || key.includes("*") || /^\d{1,20}$/.test(key)) {
            setSecretError("Enter the full preauth key.")
            return
        }

        confirmVcnAction({
            title: "Expire preauth key?",
            message: `Devices will no longer be able to join using this key for Headscale user ${namespaceId}.`,
            confirmLabel: "Expire preauth key",
            onConfirm: function expireConfirmedKey() {
                setExpiryError("")
                return expireKey.mutateAsync(key)
                    .then(function clearSecret() {
                        setSecret("")
                    })
                    .catch(function showExpiryError(error: unknown) {
                        const message = error instanceof Error ? error.message.split(key).join("[redacted]") : ""
                        setExpiryError(message || "Failed to expire the preauth key.")
                    })
                    .finally(expireKey.reset)
            },
        })
    }

    function handleRetry() {
        setExpiryError("")
        void reloadKeys()
    }

    return (
        <div className={cls.SectionContainer}>
            <p className={cls.Hint}>To expire a key, enter the full secret shown when it was created.</p>
            <form className={cls.FormWrapper} onSubmit={handleExpire} aria-label="Expire preauth key">
                <Input
                    label="Original preauth key"
                    aria-label="Original preauth key"
                    type="password"
                    autoComplete="off"
                    value={secret}
                    setValue={handleSecretChange}
                    error={secretError}
                    disabled={expireKey.isPending}
                />
                <Button type="submit" variant="danger" disabled={expireKey.isPending}>Expire key</Button>
            </form>
            {expiryError && <QueryErrorState message={expiryError} onRetry={handleRetry}/>}
        </div>
    )
}
