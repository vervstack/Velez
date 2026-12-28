import {useState} from "react"
import {useNavigate} from "react-router-dom"
import {useQueryClient} from "@tanstack/react-query"
import {parseGrpcError} from "@vervstack/chures"
import {AnimatePresence, motion} from "framer-motion"

import cls from "@/pages/login/LoginPage.module.css"
import {AUTH_GATE_QUERY_KEY} from "@/app/hooks/health/useAuthGate.ts"
import {useCredentialsStore} from "@/app/settings/creds.ts"
import {defaultBackendUrl} from "@/app/settings/defaults.ts"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {velezService} from "@/processes/api/velez.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"

function describeConnectionError(e: unknown, url: string): string {
    if (e instanceof Response) {
        return `Backend returned a non-JSON response (HTTP ${e.status}) from ${url}. Check the backend URL.`
    }
    const err = e instanceof Error ? e : null
    const isNetworkFail = err && (
        err.message === "Failed to fetch" || err.message.includes("Load failed") || err.name === "AbortError"
    )
    if (isNetworkFail) {
        return `Cannot reach ${url}. Check the backend URL (use localhost, not 0.0.0.0) and that Velez is running.`
    }
    const parsed = parseGrpcError(e)
    return parsed.message || String(e)
}

export default function LoginPage() {
    const navigate = useNavigate()
    const queryClient = useQueryClient()
    const credStore = useCredentialsStore()
    const toaster = useToaster()

    const [url, setUrl] = useState(credStore.url || defaultBackendUrl())
    const [token, setToken] = useState(credStore.token || "")
    const [error, setError] = useState("")
    const [isConnecting, setIsConnecting] = useState(false)

    async function handleConnect() {
        if (isConnecting) return
        setIsConnecting(true)

        credStore.setUrl(url)
        credStore.setToken(token)

        try {
            await velezService.ping()
            await queryClient.resetQueries({queryKey: AUTH_GATE_QUERY_KEY})
            navigate("/", {replace: true})
        } catch (e) {
            const message = describeConnectionError(e, url)
            setError(message)
            toaster.bake({title: "Error", description: message, level: "Error"})
        } finally {
            setIsConnecting(false)
        }
    }

    return (
        <div className={cls.LoginPageContainer}>
            <div className={cls.LoginCardWrapper}>
                <h1 className={cls.Title}>Connect to Velez</h1>
                <p className={cls.Hint}>Enter the node URL and admin key to connect.</p>
                <Input label="Backend URL" inputValue={url} onChange={(v) => { setUrl(v); setError(""); }}/>
                <Input label="Auth header" inputValue={token} onChange={(v) => { setToken(v); setError(""); }}/>
                <AnimatePresence initial={false}>
                    {error && (
                        <motion.div
                            className={cls.ErrorBanner}
                            role="alert"
                            initial={{opacity: 0, height: 0, y: -6}}
                            animate={{opacity: 1, height: "auto", y: 0}}
                            exit={{opacity: 0, height: 0, y: -6}}
                            transition={{duration: 0.22, ease: [0.2, 0.7, 0.2, 1]}}
                        >
                            {error}
                        </motion.div>
                    )}
                </AnimatePresence>
                <Button variant="primary" fullWidth disabled={isConnecting} onClick={handleConnect}>
                    {isConnecting ? "Connecting…" : "Connect"}
                </Button>
            </div>
        </div>
    )
}
