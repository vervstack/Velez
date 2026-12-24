import {useState} from "react"
import {Dropdown, Loader} from "@vervstack/chures"
import {useNavigate} from "react-router-dom"

import cls from "@/pages/dms/components/CreateDmsDialog/CreateDmsDialog.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {Routes} from "@/app/router/Routes"
import {AddDmsTokenMutation, CreateDmsInstanceMutation} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"

const ENGINE_OPTIONS = [{id: "cloudflare", name: "Cloudflare"}]

export default function CreateDmsDialog() {
    const [name, setName] = useState("")
    const [engine, setEngine] = useState("cloudflare")
    const [environment, setEnvironment] = useState("")
    const [token, setToken] = useState("")
    const [label, setLabel] = useState("")
    const [nameError, setNameError] = useState("")
    const [error, setError] = useState("")
    const [createdName, setCreatedName] = useState("")
    const {CloseDialog, LockClosing, UnlockClosing} = useDialog()
    const navigate = useNavigate()
    const create = CreateDmsInstanceMutation()
    const addToken = AddDmsTokenMutation()
    const pending = create.isPending || addToken.isPending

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
                {pending || createdName ? <p>Engine: Cloudflare</p> : (
                    <Dropdown label="Engine" options={ENGINE_OPTIONS} value={[engine]}
                              onChange={(ids) => setEngine(ids[0] || "cloudflare")}/>
                )}
                <Input label="Environment (optional)" inputValue={environment} onChange={setEnvironment} disabled={pending || !!createdName}/>
                <Input label="API Token (optional)" inputValue={token} onChange={setToken} type="password" disabled={pending || !!createdName}/>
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
