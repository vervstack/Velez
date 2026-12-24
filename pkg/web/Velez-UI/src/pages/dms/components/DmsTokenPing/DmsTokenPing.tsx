import {useEffect, useRef, useState} from "react"

import Button from "@/components/base/Button.tsx"
import {dmsService} from "@/processes/api/dms.ts"

interface Props { engineType: string; token: string; disabled?: boolean }

export default function DmsTokenPing({engineType, token, disabled}: Props) {
    const [pending, setPending] = useState(false)
    const [status, setStatus] = useState("")
    const [error, setError] = useState("")
    const version = useRef(0)

    useEffect(() => {
        version.current += 1
        setStatus("")
        setError("")
    }, [token, engineType])

    function handlePing() {
        const currentVersion = version.current
        setPending(true)
        setStatus("")
        setError("")
        dmsService.pingDmsToken({engineType, token: token.trim()})
            .then(result => {
                if (version.current === currentVersion) setStatus(`Token is valid — ${result.zones?.length || 0} zone(s) accessible`)
            })
            .catch((err: unknown) => {
                if (version.current === currentVersion) setError(err instanceof Error && err.message ? err.message : "Token check failed")
            })
            .finally(() => setPending(false))
    }

    return <div style={{display: "inline-flex", alignItems: "center", gap: "0.5rem", flexWrap: "wrap"}}>
        <Button variant="ghost" onClick={handlePing} disabled={disabled || !token.trim() || pending}>Ping token</Button>
        {status && <span role="status">{status}</span>}
        {error && <span role="alert">{error}</span>}
    </div>
}
