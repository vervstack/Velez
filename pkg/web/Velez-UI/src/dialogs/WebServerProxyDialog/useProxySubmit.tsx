import {useState} from "react"

import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {
    buildConfig, certificateFromDomain, dindNetworks, siteFileName, upstreamFromDomain,
} from "@/dialogs/WebServerProxyDialog/processes/config.ts"
import type {CertificateMode, ProxyMode} from "@/dialogs/WebServerProxyDialog/processes/config.ts"
import WebServerReloadErrorDialog from "@/dialogs/WebServerReloadErrorDialog/WebServerReloadErrorDialog.tsx"
import {serviceContainerFilter, useListContainersQuery} from "@/processes/queries/containers.ts"
import {useListDindsQuery} from "@/processes/queries/dinds.ts"
import {useListNetworksQuery} from "@/processes/queries/networks.ts"
import {createWebServerProxy, WebServerProxyError} from "@/processes/webServerProxy.ts"

interface Values {
    serviceName: string
    environment: string
    domain: string
    mode: ProxyMode
    targets: string[]
    upstream?: string
    certificate: CertificateMode
    certificateName?: string
}

export default function useProxySubmit(values: Values) {
    const {CloseDialog, OpenDialog, LockClosing, UnlockClosing} = useDialog()
    const toaster = useToaster()
    const [error, setError] = useState("")
    const [busy, setBusy] = useState(false)
    const dinds = useListDindsQuery()
    const networks = useListNetworksQuery(values.environment, true)
    const containers = useListContainersQuery(serviceContainerFilter(values.serviceName))
    const names = (dinds.data?.dinds ?? []).map(item => item.name ?? "").filter(Boolean)

    function handleSubmit() {
        setError("")
        const activeTargets = values.mode === "reverse" ? values.targets.slice(0, 1) : values.targets
        let content: string
        try {
            content = buildConfig({...values, targets: activeTargets,
                upstreamName: values.upstream ?? upstreamFromDomain(values.domain),
                certificateName: values.certificateName ?? certificateFromDomain(values.domain, values.certificate)})
        } catch (e) {
            setError((e as Error).message)
            return
        }
        if (dinds.isLoading || dinds.isError) {
            setError("Could not load DinD services. Retry before creating the proxy.")
            return
        }
        const needed = dindNetworks(activeTargets, names)
        const candidates = containers.data?.containers ?? []
        if (needed.length && (networks.isLoading || networks.isError || containers.isLoading || containers.isError ||
            candidates.length !== 1 || !candidates[0].name)) {
            setError("Could not identify the WebServer container or its networks. Check the service and retry.")
            return
        }
        const containerName = candidates[0]?.name ?? ""
        const selected = needed.map(name => (networks.data?.networks ?? []).find(network => network.name === name))
        if (selected.some(network => !network?.id)) {
            setError("A required DinD network could not be found in this environment.")
            return
        }
        const fileName = siteFileName(values.domain)
        setBusy(true)
        LockClosing()
        createWebServerProxy(
            values.serviceName, fileName, content, selected, containerName, candidates[0]?.id, values.environment,
        ).finally(() => { UnlockClosing(); setBusy(false) }).then(() => {
            toaster.bake({title: "Proxy created", description: fileName, level: "Info"})
            CloseDialog()
        }).catch((err: Error) => {
            if (err instanceof WebServerProxyError && err.enabled) {
                OpenDialog(<WebServerReloadErrorDialog
                    serviceName={values.serviceName} output={err.message} onClose={CloseDialog}
                />)
            } else setError(err.message)
        })
    }
    return {handleSubmit, error, busy, names, dinds}
}
