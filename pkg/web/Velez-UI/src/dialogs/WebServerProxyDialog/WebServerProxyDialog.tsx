import {useMemo, useState} from "react"
import {Dropdown, DropdownOption} from "@vervstack/chures"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import Button from "@/components/base/Button.tsx"
import Input from "@/components/base/Input.tsx"
import DialogShell from "@/components/DialogShell/DialogShell.tsx"
import DindRow from "@/dialogs/WebServerProxyDialog/DindRow.tsx"
import TargetRow from "@/dialogs/WebServerProxyDialog/TargetRow.tsx"
import cls from "@/dialogs/WebServerProxyDialog/WebServerProxyDialog.module.css"
import {certificateFromDomain, upstreamFromDomain} from "@/dialogs/WebServerProxyDialog/processes/config.ts"
import type {CertificateMode, ProxyMode} from "@/dialogs/WebServerProxyDialog/processes/config.ts"
import useProxySubmit from "@/dialogs/WebServerProxyDialog/useProxySubmit.tsx"

interface Props {
    serviceName: string
    environment: string
}

export default function WebServerProxyDialog({serviceName, environment}: Props) {
    const {CloseDialog} = useDialog()
    const [domain, setDomain] = useState("")
    const [mode, setMode] = useState<ProxyMode>("reverse")
    const [targets, setTargets] = useState([""])
    const [upstream, setUpstream] = useState<string | undefined>()
    const [certificate, setCertificate] = useState<CertificateMode>("http")
    const [certificateName, setCertificateName] = useState<string | undefined>()
    const [dind, setDind] = useState("")
    const [port, setPort] = useState("")
    const {handleSubmit, error, busy, names, dinds} = useProxySubmit({
        serviceName, environment, domain, mode, targets, upstream, certificate, certificateName,
    })
    const options: DropdownOption[] = useMemo(() => names.map(name => ({id: name, name})), [names])

    function updateTarget(index: number, value: string) {
        setTargets(previous => previous.map((target, i) => i === index ? value : target))
    }

    function addDind() {
        const target = `${dind}:${port}`
        if (mode === "reverse") setTargets([target])
        else setTargets(previous => previous.length === 1 && !previous[0] ? [target] : [...previous, target])
    }

    return <div className={cls.WebServerProxyDialogContainer}>
        <DialogShell title="Reverse proxy" onClose={busy ? undefined : CloseDialog}>
            <div className={cls.Fields}>
                <Input label="Domain" inputValue={domain} onChange={setDomain} placeholder="app.example.ru"/>
                <Dropdown
                    label="Mode"
                    options={[{id: "reverse", name: "Reverse proxy"}, {id: "subdomain", name: "Subdomain proxy"}]}
                    value={[mode]}
                    onChange={ids => setMode(ids[0] === "subdomain" ? "subdomain" : "reverse")}
                    portal
                />
                {mode === "subdomain" && <Input
                    label="Upstream name" inputValue={upstream ?? upstreamFromDomain(domain)} onChange={setUpstream}
                />}
                {(mode === "reverse" ? targets.slice(0, 1) : targets).map((target, index) => <TargetRow
                    key={index} target={target} index={index} mode={mode} removable={targets.length > 1}
                    onChange={value => updateTarget(index, value)}
                    onRemove={() => setTargets(targets.filter((_, i) => i !== index))}
                />)}
                {mode === "subdomain" && <Button variant="secondary" onClick={() => setTargets([...targets, ""])}>
                    Add backend
                </Button>}
                <Dropdown
                    label="DinD (optional)" options={options} value={dind ? [dind] : []}
                    onChange={ids => setDind(ids[0] ?? "")} isLoading={dinds.isLoading} portal
                />
                {dinds.isError && <p>Could not load DinD services. <Button sm onClick={() => void dinds.refetch()}>
                    Retry
                </Button></p>}
                <DindRow port={port} setPort={setPort} addDind={addDind} disabled={!dind || !port}/>
                <Dropdown
                    label="Certificate"
                    options={[{id: "http", name: "HTTP only"}, {id: "domain", name: "Per-domain ACME certificate"},
                        {id: "wildcard", name: "Wildcard certificate"}]}
                    value={[certificate]}
                    onChange={ids => {
                        setCertificate(ids[0] === "domain" || ids[0] === "wildcard" ? ids[0] : "http")
                        setCertificateName(undefined)
                    }}
                    portal
                />
                {certificate !== "http" && <Input
                    label="Certificate name" inputValue={certificateName ?? certificateFromDomain(domain, certificate)}
                    onChange={setCertificateName}
                />}
                {certificate !== "http" && <p>
                    Issue the certificate first using Certs (ACME). Wildcard certificates require DNS ACME.
                </p>}
                {error && <pre className={cls.Error} role="alert">{error}</pre>}
            </div>
            <div className={cls.Actions}>
                <Button variant="secondary" onClick={CloseDialog} disabled={busy}>Cancel</Button>
                <Button onClick={handleSubmit} disabled={busy}>{busy ? "Creating…" : "Create proxy"}</Button>
            </div>
        </DialogShell>
    </div>
}
