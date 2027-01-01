import {useState} from "react"

import cls from "@/widgets/service/ObservabilityConnectionSection/CredentialRow.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import {copyText} from "@/processes/clipboard.ts"

const MASKED_VALUE = "••••••••"

interface Props {
    label: string
    value?: string
    isSecret?: boolean
}

export default function CredentialRow({label, value, isSecret = false}: Props) {
    const [isRevealed, setIsRevealed] = useState(false)
    const toaster = useToaster()

    function handleCopy() {
        if (!value) return
        void copyText(value).then((copied) => {
            toaster.bake(copied
                ? {title: `${label} copied`, description: "", level: "Info"}
                : {title: "Copy failed", description: "Clipboard unavailable.", level: "Error"})
        })
    }

    if (!value) return null

    return (
        <div className={cls.Row}>
            <span className={cls.Label}>{label}</span>
            <span className={cls.Value}>{isSecret && !isRevealed ? MASKED_VALUE : value}</span>
            <div className={cls.Actions}>
                {isSecret && (
                    <Button size="action" onClick={() => setIsRevealed((prev) => !prev)}>
                        {isRevealed ? "Hide" : "Reveal"}
                    </Button>
                )}
                <Button size="action" onClick={handleCopy}>Copy</Button>
            </div>
        </div>
    )
}
