import {useState} from "react"

import cls from "@/pages/container-registry/components/RegistryInstanceCredentials/RegistryInstanceCredentials.module.css"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import {GetRegistryInstanceCredentialsQuery} from "@/processes/queries/registry_instances.ts"
import {copyText} from "@/processes/clipboard.ts"

interface Props {
    name: string
    username: string
}

const MASKED_PASSWORD = "••••••••••••"

export default function RegistryInstanceCredentials({name, username}: Props) {
    const [revealed, setRevealed] = useState(false)
    const toaster = useToaster()

    const credentialsQuery = GetRegistryInstanceCredentialsQuery(name)

    function copyToClipboard(text: string) {
        void copyText(text).then(function onCopied(isCopied) {
            toaster.bake(isCopied
                ? {title: "Docker login command copied", description: name, level: "Info"}
                : {title: "Copy failed", description: "Clipboard unavailable.", level: "Error"})
        })
    }

    function buildDockerLoginCommand(registryUrl: string, password: string): string {
        return `docker login ${registryUrl} -u ${username} -p ${password}`
    }

    function handleCredentialsUnavailable() {
        toaster.bake({
            title: "Password unavailable",
            description: `${name}'s credentials were lost, likely after a server restart. Recreate the instance to get a new password.`,
            level: "Error",
        })
    }

    function handleToggleReveal() {
        if (revealed) {
            setRevealed(false)
            return
        }
        setRevealed(true)
        if (!credentialsQuery.data) {
            credentialsQuery.refetch().catch(handleCredentialsUnavailable)
        }
    }

    function handleCopyDockerLogin() {
        if (credentialsQuery.data?.password && credentialsQuery.data?.registryUrl) {
            copyToClipboard(buildDockerLoginCommand(credentialsQuery.data.registryUrl, credentialsQuery.data.password))
            return
        }

        credentialsQuery.refetch()
            .then(function onFetched(result) {
                if (result.data?.password && result.data?.registryUrl) {
                    copyToClipboard(buildDockerLoginCommand(result.data.registryUrl, result.data.password))
                }
            })
            .catch(handleCredentialsUnavailable)
    }

    const passwordValue = revealed && credentialsQuery.data?.password
        ? credentialsQuery.data.password
        : MASKED_PASSWORD

    return (
        <div className={cls.RegistryInstanceCredentialsContainer}>
            <div className={cls.TokenRow}>
                <span className={cls.Label}>Username</span>
                <span className={cls.Value}>{username}</span>
            </div>
            <div className={cls.TokenRow}>
                <span className={cls.Label}>Password</span>
                <span className={cls.Value}>
                    {credentialsQuery.isFetching ? "loading…" : passwordValue}
                </span>
                <Button sm onClick={handleToggleReveal}>
                    {revealed ? "Hide" : "Reveal"}
                </Button>
            </div>
            <div className={cls.ActionsRow}>
                <Button sm onClick={handleCopyDockerLogin}>
                    Copy docker login command
                </Button>
            </div>
        </div>
    )
}
