import {useState} from "react"
import type {KeyboardEvent} from "react"
import {ConfirmDialog} from "@vervstack/chures"
import {useNavigate, useParams} from "react-router-dom"

import cls from "@/pages/dms/DmsServicePage.module.css"
import CloudflareIcon from "@/assets/icons/services/cloudflare.svg"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {Routes} from "@/app/router/Routes"
import {DropDmsInstanceMutation, useDmsInstanceQuery} from "@/processes/queries/dms.ts"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import DmsKeys from "@/pages/dms/components/DmsKeys/DmsKeys.tsx"
import DmsZones from "@/pages/dms/components/DmsZones/DmsZones.tsx"
import DmsAssign from "@/pages/dms/components/DmsAssign/DmsAssign.tsx"

const tabs = ["Keys", "Zones & DNS", "Assign domain"]

export default function DmsServicePage() {
    const {key = ""} = useParams()
    const query = useDmsInstanceQuery(key)
    const drop = DropDmsInstanceMutation()
    const navigate = useNavigate()
    const {OpenDialog, CloseDialog} = useDialog()
    const [tab, setTab] = useState("Keys")
    const [error, setError] = useState("")
    const instance = query.data?.instance
    const name = instance?.name || key

    function handleTabKey(event: KeyboardEvent<HTMLDivElement>) {
        if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return
        event.preventDefault()
        const index = tabs.indexOf(tab)
        const next = event.key === "Home" ? 0 : event.key === "End" ? tabs.length - 1
            : (index + (event.key === "ArrowRight" ? 1 : -1) + tabs.length) % tabs.length
        setTab(tabs[next])
        event.currentTarget.querySelectorAll<HTMLButtonElement>("[role=tab]")[next]?.focus()
    }

    function handleDrop() {
        setError("")
        function confirmDrop() {
            return drop.mutateAsync({name}).then(() => {
                CloseDialog()
                navigate(Routes.DMS)
            }).catch((err: Error) => {
                CloseDialog()
                setError(`Failed to drop DMS instance: ${err.message}`)
            })
        }
        OpenDialog(<ConfirmDialog danger title="Drop DMS instance?"
            message="The Velez DMS instance, stored API token secrets, and local bindings will be deleted. DNS records already created at the provider are kept."
            confirmLabel="Drop" onConfirm={confirmDrop} onClose={CloseDialog}/>)
    }

    if (query.isLoading) return <SkeletonLoader shape="block" width="100%" height="12rem"/>
    if (query.isError || !instance) return <QueryErrorState message="Failed to load DMS instance." onRetry={query.refetch}/>

    return <div className={cls.DmsServicePageContainer}>
        <div className={cls.Header}>
            <div className={cls.TitleGroup}>
                <div className={cls.TitleRow}><img src={CloudflareIcon} alt="Cloudflare" className={cls.ProviderIcon}/><h1>{name}</h1></div>
                <p className={cls.EngineLine}>Engine: {instance.engineType || "cloudflare"}{instance.environment && ` · Environment: ${instance.environment}`}</p>
            </div>
            <Button variant="danger" onClick={handleDrop}>Drop</Button>
        </div>
        {error && <p role="alert">{error}</p>}
        <div className={cls.Tabs} role="tablist" aria-label="DMS sections" onKeyDown={handleTabKey}>
            {tabs.map((item, index) => <button key={item} id={`dms-tab-${index}`} role="tab" type="button"
                tabIndex={tab === item ? 0 : -1} aria-controls="dms-panel"
                aria-selected={tab === item} onClick={() => setTab(item)}>{item}</button>)}
        </div>
        <div id="dms-panel" role="tabpanel" aria-labelledby={`dms-tab-${tabs.indexOf(tab)}`}>
            {tab === "Keys" && <DmsKeys instanceName={name} engineType={instance.engineType || "cloudflare"}/>}
            {tab === "Zones & DNS" && <DmsZones instanceName={name}/>}
            {tab === "Assign domain" && <DmsAssign instanceName={name}/>}
        </div>
    </div>
}
