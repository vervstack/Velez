import {Dropdown, Input} from "@vervstack/chures"
import {useMemo, useState} from "react"

import type {CouchdbBackend} from "@/app/api/velez/haproxy_api.pb"
import {CouchdbBackendRole} from "@/processes/api/haproxy.ts"
import Button from "@/components/base/Button.tsx"
import Choice from "@/components/base/Choice.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {COUCHDB_DEFAULT_PORT, parsePort} from "@/dialogs/CreateHaproxyInstanceDialog/haproxyWizardContext.ts"
import cls from "@/dialogs/CreateHaproxyInstanceDialog/CreateHaproxyInstanceDialog.module.css"
import {haproxyService} from "@/processes/api/haproxy.ts"
import {canAttachNetwork} from "@/processes/mappings/networks.ts"
import {useListCouchdbInstancesQuery} from "@/processes/queries/couchdb.ts"
import {useListNetworksQuery} from "@/processes/queries/networks.ts"

interface Props {
    backends: CouchdbBackend[]
    sidecarContainerId?: string
    onAdd(backend: CouchdbBackend): void
    onCancel(): void
}

type NetworkMode = "tailscale" | "docker" | "public"

const MODES: {id: NetworkMode; name: string}[] = [
    {id: "tailscale", name: "Tailscale"},
    {id: "docker", name: "Docker network"},
    {id: "public", name: "Public internet"},
]

export default function CouchdbEditor({backends, sidecarContainerId, onAdd, onCancel}: Props) {
    const [source, setSource] = useState<"velez" | "own">("velez")
    const [serviceName, setServiceName] = useState("")
    const [mode, setMode] = useState<NetworkMode>("public")
    const [networkId, setNetworkId] = useState("")
    const [host, setHost] = useState("")
    const [port, setPort] = useState(String(COUCHDB_DEFAULT_PORT))
    const [isChecking, setIsChecking] = useState(false)
    const [error, setError] = useState("")

    const couchdbQuery = useListCouchdbInstancesQuery()
    const networks = useListNetworksQuery("", true)
    const instances = couchdbQuery.data?.instances

    const couchdbOptions = (instances ?? []).flatMap((instance) => {
        if (!instance.name || backends.some((backend) => backend.velezService === instance.name)) return []

        const name = instance.displayName || instance.name
        return [{id: instance.name, name: instance.environment ? `${name} (${instance.environment})` : name}]
    })
    const networkOptions = (networks.data?.networks ?? []).flatMap((network) =>
        canAttachNetwork(network) && network.isIccEnabled && network.name && network.id
            ? [{id: network.id, name: network.name}]
            : [])

    const backend = useMemo<CouchdbBackend | undefined>(() => {
        const role = backends.length === 0 ? CouchdbBackendRole.PRIMARY : CouchdbBackendRole.BACKUP
        if (source === "velez" && serviceName) {
            const selected = instances?.find((instance) => instance.name === serviceName)
            return {name: serviceName, velezService: serviceName, environment: selected?.environment, role}
        }

        const hostValue = host.trim().replace(/^\[([^\]]+)\]$/, "$1")
        const portValue = parsePort(port)
        if (source !== "own" || !hostValue || !portValue) return
        if ((mode === "tailscale" && !sidecarContainerId) || (mode === "docker" && !networkId)) return

        const endpoint = {host: hostValue, port: portValue}
        const connectionTarget = mode === "docker" ? {dockerNetwork: networkId} :
            mode === "tailscale" ? {tailscaleEndpoint: endpoint} : {publicEndpoint: endpoint}
        let number = backends.length + 1
        while (backends.some((item) => item.name === `couchdb-${number}`)) number++

        return {name: `couchdb-${number}`, endpoint, role, connectionTarget}
    }, [backends, host, instances, mode, networkId, port, serviceName, sidecarContainerId, source])

    function handleAdd() {
        if (!backend || isChecking) return

        setIsChecking(true)
        setError("")

        haproxyService.validateCouchdbBackend({backend, sidecarContainerId})
            .then((result) => {
                if (result.ok) onAdd(backend)
                else setError(result.errorMessage || "CouchDB did not answer /_up.")
            })
            .catch((failure: unknown) => {
                setError(failure instanceof Error ? failure.message : String(failure))
            })
            .finally(() => setIsChecking(false))
    }

    return (
        <div className={cls.Backend}>
            <div className={cls.Options} role="group" aria-label="CouchDB instance source">
                <Choice title="Pick from Velez CouchDB instances" active={source === "velez"}
                        onClick={() => setSource("velez")}/>
                <Choice title="Setup my own CouchDB instance" active={source === "own"}
                        onClick={() => setSource("own")}/>
            </div>
            {source === "velez" && (
                <>
                    {couchdbQuery.isLoading && <SkeletonLoader shape="line"/>}
                    {couchdbQuery.isError && <QueryErrorState message="Failed to load CouchDB instances."
                                                              onRetry={couchdbQuery.refetch}/>}
                    {couchdbQuery.isSuccess && (
                        <Dropdown label="CouchDB instance" options={couchdbOptions} portal
                                  value={serviceName ? [serviceName] : []}
                                  onChange={(ids) => setServiceName(ids[0] ?? "")}/>
                    )}
                </>
            )}
            {source === "own" && (
                <>
                    <div className={cls.Options} role="group" aria-label="Network access">
                        {MODES.map(({id, name}) => {
                            const isDisabled = id === "tailscale" && !sidecarContainerId
                            return (
                                <div className={cls.Option} key={id}
                                     title={isDisabled ? "Set up a VCN sidecar to use Tailscale" : undefined}>
                                    <Choice title={name} active={mode === id} disabled={isDisabled}
                                            onClick={() => setMode(id)}/>
                                </div>
                            )
                        })}
                    </div>
                    {mode === "docker" && (
                        <>
                            {networks.isLoading && <SkeletonLoader shape="line"/>}
                            {networks.isError && <QueryErrorState message="Failed to load Docker networks."
                                                                  onRetry={networks.refetch}/>}
                            {networks.isSuccess && (
                                <Dropdown label="Docker network" options={networkOptions} portal
                                          value={networkId ? [networkId] : []}
                                          onChange={(ids) => setNetworkId(ids[0] ?? "")}/>
                            )}
                        </>
                    )}
                    <div className={cls.Endpoint}>
                        <Input label="Host" value={host} setValue={setHost}/>
                        <Input label="Port" value={port} setValue={setPort}/>
                    </div>
                </>
            )}
            <div className={cls.Actions}>
                <small role="status" className={error ? cls.Unreachable : undefined}>
                    {isChecking ? "Checking CouchDB /_up…" : error}
                </small>
                <Button variant="primary" disabled={!backend || isChecking} onClick={handleAdd}>
                    Validate & add
                </Button>
                <Button variant="secondary" onClick={onCancel}>Cancel</Button>
            </div>
        </div>
    )
}
