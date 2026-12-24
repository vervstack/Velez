import {useState} from "react"
import {Dropdown, Loader} from "@vervstack/chures"
import {useNavigate} from "react-router-dom"

import cls from "@/pages/dms/components/CreateDmsDialog/CreateDmsDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {Routes} from "@/app/router/Routes"
import {AddDmsTokenMutation, CreateDmsInstanceMutation} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DmsTokenPing from "@/pages/dms/components/DmsTokenPing/DmsTokenPing.tsx"

const ENGINE_OPTIONS = [{id: "cloudflare", name: "Cloudflare"}]
const ENGINE_SPECS: Record<string, {
    tokenLabel: string
    tokenPlaceholder: string
    tokenHint: string
    permissionsHint: string
    tokenUrl: string
    permissions: string[]
}> = {
    cloudflare: {
        tokenLabel: "Cloudflare API Token",
        tokenPlaceholder: "Enter your Cloudflare API token",
        tokenHint: "Use a token with access to the zones DMS will manage.",
        permissionsHint: "Create a token in Cloudflare Dashboard (My Profile → API Tokens).",
        tokenUrl: "https://dash.cloudflare.com/profile/api-tokens",
        permissions: [
            "Permissions: Zone → Zone → Read",
            "Permissions: Zone → DNS → Edit",
            "Zone Resources: Include the specific zone(s) you want DMS to manage (e.g. vervstack.ru), or All zones from an account",
            "Tip: the Cloudflare template \"Edit zone DNS\" includes Zone:Read and DNS:Edit — scope it to your zone.",
        ],
    },
}

export default function CreateDmsDialog() {
    const [name, setName] = useState("")
    const [engine, setEngine] = useState("cloudflare")
    const [environment, setEnvironment] = useState("")
    const [token, setToken] = useState("")
    const [label, setLabel] = useState("")
    const [nameError, setNameError] = useState("")
    const [tokenError, setTokenError] = useState("")
    const [error, setError] = useState("")
    const [createdName, setCreatedName] = useState("")
    const {CloseDialog, LockClosing, UnlockClosing} = useDialog()
    const navigate = useNavigate()
    const create = CreateDmsInstanceMutation()
    const addToken = AddDmsTokenMutation()
    const pending = create.isPending || addToken.isPending
    const spec = ENGINE_SPECS[engine]

    function handleTokenChange(value: string) {
        setToken(value)
        if (value.trim()) setTokenError("")
    }

    function openInstance(instanceName: string) {
        UnlockClosing()
        CloseDialog()
        navigate(`${Routes.Service}/${encodeURIComponent(instanceName)}`)
    }

    function handleSubmit() {
        const trimmedName = name.trim()
        if (!trimmedName) {
            setNameError("Name is required")
            return
        }
        setNameError("")
        if (!token.trim()) {
            setTokenError("API token is required")
            return
        }
        setTokenError("")
        setError("")
        LockClosing()
        create.mutateAsync({name: trimmedName, engineType: engine, environment: environment.trim()})
            .then(() => {
                if (!token.trim()) {
                    openInstance(trimmedName)
                    return
                }
                return addToken.mutateAsync({instanceName: trimmedName, engineType: engine, token: token.trim(), label: label.trim()})
                    .then(() => openInstance(trimmedName))
                    .catch((err: Error) => {
                        setCreatedName(trimmedName)
                        setError(`The DMS instance was created, but adding the token failed: ${err.message}`)
                    })
            })
            .catch((err: Error) => setError(`Failed to create DMS instance: ${err.message}`))
            .finally(UnlockClosing)
    }

    return (
        <div className={cls.CreateDmsDialogContainer} role="dialog" aria-label="Create DMS">
            <div className={cls.Header}>
                <h2>Create DMS</h2>
                <Button variant="ghost" onClick={CloseDialog} disabled={pending} ariaLabel="Close">✕</Button>
            </div>
            <div className={cls.Fields}>
                <Input label="Name" inputValue={name} onChange={setName} error={nameError} disabled={pending || !!createdName}/>
                {pending || createdName ? <p>Engine: {ENGINE_OPTIONS.find(option => option.id === engine)?.name}</p> : (
                    <Dropdown label="Engine" options={ENGINE_OPTIONS} value={[engine]}
                              onChange={(ids) => setEngine(ids[0] || "cloudflare")}/>
                )}
                <Input label="Environment (optional)" inputValue={environment} onChange={setEnvironment} disabled={pending || !!createdName}/>
                <Input label={spec.tokenLabel} inputValue={token} onChange={handleTokenChange} type="password"
                       error={tokenError} placeholder={spec.tokenPlaceholder} hint={spec.tokenHint}
                       disabled={pending || !!createdName}/>
                <DmsTokenPing engineType={engine} token={token} disabled={pending || !!createdName}/>
                <div className={cls.TokenGuide}>
                    <p>{spec.permissionsHint} <a href={spec.tokenUrl} target="_blank" rel="noreferrer">Open API Tokens</a></p>
                    <ul>{spec.permissions.map(permission => <li key={permission}>{permission}</li>)}</ul>
                </div>
                <Input label="Token Label (optional)" inputValue={label} onChange={setLabel} disabled={pending || !!createdName}/>
                {error && <p role="alert">{error}</p>}
                {createdName
                    ? <Button variant="primary" onClick={() => openInstance(createdName)}>Open instance</Button>
                    : <Button variant="primary" onClick={handleSubmit} disabled={pending}
                              leftIcon={pending ? <Loader size="sm"/> : undefined}>
                        {pending ? "Creating…" : "Create DMS"}
                    </Button>}
            </div>
        </div>
    )
}
