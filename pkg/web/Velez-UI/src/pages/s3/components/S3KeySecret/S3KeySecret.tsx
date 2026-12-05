import {useState} from "react"

import cls from "@/pages/s3/components/S3KeySecret/S3KeySecret.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {GetS3KeyCredentialsQuery} from "@/processes/queries/s3.ts"
import S3CredentialRow from "@/components/S3CredentialRow/S3CredentialRow.tsx"
import Button from "@/components/base/Button.tsx"
import {copyText} from "@/processes/clipboard.ts"

const MASKED_SECRET = "••••••••••••"

interface Props {
    instanceName: string
    accessKeyId: string
}

export default function S3KeySecret({instanceName, accessKeyId}: Props) {
    const [isRevealed, setIsRevealed] = useState(false)
    const toaster = useToaster()

    const credentialsQuery = GetS3KeyCredentialsQuery(instanceName, accessKeyId)
    const secret = credentialsQuery.data?.secretAccessKey

    function copyToClipboard(value: string) {
        void copyText(value).then(function onCopied(isCopied) {
            toaster.bake(isCopied
                ? {title: "Secret copied", description: accessKeyId, level: "Info"}
                : {title: "Copy failed", description: "Clipboard unavailable.", level: "Error"})
        })
    }

    function handleToggleReveal() {
        if (isRevealed) {
            setIsRevealed(false)
            return
        }
        setIsRevealed(true)
        if (!secret) {
            credentialsQuery.refetch().catch(toaster.catchGrpc)
        }
    }

    function handleCopy() {
        if (secret) {
            copyToClipboard(secret)
            return
        }

        credentialsQuery.refetch()
            .then(function onFetched(result) {
                if (result.data?.secretAccessKey) copyToClipboard(result.data.secretAccessKey)
            })
            .catch(toaster.catchGrpc)
    }

    const shownSecret = isRevealed && secret ? secret : MASKED_SECRET

    return (
        <div className={cls.S3KeySecretContainer}>
            <span className={cls.Value}>{credentialsQuery.isFetching ? "loading…" : shownSecret}</span>
            <div className={cls.Actions}>
                <Button sm onClick={handleToggleReveal}>{isRevealed ? "Hide" : "Reveal"}</Button>
                <Button sm onClick={handleCopy}>Copy</Button>
            </div>
            {isRevealed && credentialsQuery.data && (
                <>
                    <S3CredentialRow label="S3 endpoint" value={credentialsQuery.data.s3Endpoint}/>
                    <S3CredentialRow label="Docker network" value={credentialsQuery.data.internalS3Endpoint}/>
                </>
            )}
        </div>
    )
}
