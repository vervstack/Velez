import {useState} from "react"

import cls from "@/components/S3CredentialRow/S3CredentialRow.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import {copyText} from "@/processes/clipboard.ts"

const MASKED_VALUE = "••••••••••••"

interface Props {
    label: string
    value?: string
    isSecret?: boolean
}

export default function S3CredentialRow({label, value, isSecret = false}: Props) {
    const [isRevealed, setIsRevealed] = useState(false)
    const toaster = useToaster()

    function handleToggleReveal() {
        setIsRevealed(!isRevealed)
    }

    function handleCopy() {
        if (!value) return

        void copyText(value).then(function onCopied(isCopied) {
            toaster.bake(isCopied
                ? {title: `${label} copied`, description: "", level: "Info"}
                : {title: "Copy failed", description: "Clipboard unavailable.", level: "Error"})
        })
    }

    if (!value) return null

    return (
        <div className={cls.S3CredentialRowContainer}>
            <span className={cls.Label}>{label}</span>
            <span className={cls.Value}>{isSecret && !isRevealed ? MASKED_VALUE : value}</span>
            <div className={cls.Actions}>
                {isSecret && (
                    <Button sm onClick={handleToggleReveal}>{isRevealed ? "Hide" : "Reveal"}</Button>
                )}
                <Button sm onClick={handleCopy}>Copy</Button>
            </div>
        </div>
    )
}
