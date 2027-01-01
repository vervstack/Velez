import {useRef, useState} from "react"
import {useMutation} from "@tanstack/react-query"

import cls from "@/dialogs/PluginManageDialog/plugins/grafana/GrafanaPluginForm.module.css"
import type {PingObservabilityTargetRequest} from "@/processes/api/observability.ts"
import {observabilityService} from "@/processes/api/observability.ts"
import {validateHttpUrl} from "@/dialogs/PluginManageDialog/plugins/grafana/processes/grafanaFormModel.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import AnimatedReveal from "@/components/AnimatedReveal/AnimatedReveal.tsx"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"

interface Props {
    url: string
    onChange: (url: string) => void
    kind: string
    label?: string
    placeholder?: string
    externalError?: string
}

export default function PingableUrlInput({url, onChange, kind, label, placeholder, externalError}: Props) {
    const [localError, setLocalError] = useState<string | undefined>(undefined)
    const [resultMessage, setResultMessage] = useState<string | undefined>(undefined)
    const [resultOk, setResultOk] = useState(false)
    const lastMessageRef = useRef("")
    const pingMutation = useMutation({
        mutationFn: (req: PingObservabilityTargetRequest) => observabilityService.pingTarget(req),
    })
    const toaster = useToaster()

    function rememberMessage(message: string) {
        lastMessageRef.current = message
        setResultMessage(message)
    }

    function handleUrlChange(next: string) {
        setLocalError(undefined)
        pingMutation.reset()
        onChange(next)
    }

    function handlePing() {
        const urlError = validateHttpUrl(url, true)
        if (urlError) {
            setLocalError(urlError)
            rememberMessage(urlError)
            setResultOk(false)
            return
        }
        setLocalError(undefined)
        rememberMessage("Checking…")
        setResultOk(false)
        pingMutation.mutateAsync({url: url.trim(), kind})
            .then((res) => {
                const message = res.ok
                    ? `Reachable${res.message ? ` — ${res.message}` : ""}`
                    : (res.message || "Target is not reachable")
                setResultOk(Boolean(res.ok))
                rememberMessage(message)
                if (!res.ok) toaster.bake({title: "Ping failed", description: message, level: "Warn"})
            })
            .catch((err: Error) => {
                setResultOk(false)
                rememberMessage(err.message || "Ping request failed")
                toaster.catchGrpc(err)
            })
    }

    const errorText = externalError || localError
    const showChecking = pingMutation.isPending

    return (
        <div className={cls.FieldGroup}>
            {label && <span className={cls.FieldLabel}>{label}</span>}
            <div className={cls.PingRow}>
                <div className={cls.PingInputGrow}>
                    <Input
                        inputValue={url}
                        onChange={handleUrlChange}
                        placeholder={placeholder ?? "https://grafana.example.com"}
                        error={errorText}
                    />
                </div>
                <Button
                    variant="secondary"
                    size="action"
                    onClick={handlePing}
                    disabled={pingMutation.isPending || !url.trim()}
                >
                    {showChecking ? "Checking…" : "Ping"}
                </Button>
            </div>
            <AnimatedReveal open={Boolean(resultMessage) && !errorText}>
                <span
                    className={resultOk ? cls.OkText : cls.ErrorText}
                    role={resultOk ? "status" : "alert"}
                >
                    {resultMessage ?? lastMessageRef.current}
                </span>
            </AnimatedReveal>
        </div>
    )
}
