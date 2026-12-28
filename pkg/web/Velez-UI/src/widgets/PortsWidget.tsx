import {useEffect, useMemo, useState} from "react"

import PortMapping from "@/components/smerd/PortMapping.tsx"
import ValuesMapping from "@/components/complex/mapping/ValuesMapping.tsx"
import {Port} from "@/model/smerds/Smerds.ts"
import {expandAvailablePorts, isPortAvailable} from "@/processes/availablePorts.ts"
import {useVersionQuery} from "@/processes/queries/version.ts"

interface PortsWidgetProps {
    ports: Port[]
    onChange?: (ports: Port[]) => void

    isRunning?: boolean
    onValidityChange?: (hasInvalidPorts: boolean) => void
}

export default function PortsWidget({ports, onChange, isRunning, onValidityChange}: PortsWidgetProps) {
    const [validity, setValidity] = useState<Record<number, {port: number | null, isValid: boolean}>>({})
    const versionQuery = useVersionQuery()
    const configuredRanges = versionQuery.data?.availablePorts ?? []
    const availablePorts = useMemo(() => expandAvailablePorts(configuredRanges), [configuredRanges])
    const isPortPoolKnown = versionQuery.data?.availablePorts !== undefined
    const hasInvalidPorts = ports.some((port, index) => {
        if (port.exposedPort === null) return false
        const result = validity[index]
        return !result || result.port !== port.exposedPort || !result.isValid
    })

    useEffect(() => {
        onValidityChange?.(hasInvalidPorts)
    }, [hasInvalidPorts, onValidityChange])

    function exposedPortError(port: Port): string | undefined {
        if (!isPortPoolKnown || port.exposedPort === null || port.exposedPort <= 0 ||
            isPortAvailable(availablePorts, port.exposedPort)) {
            return undefined
        }

        const ranges = configuredRanges.length > 0 ? configuredRanges.join(", ") : "no ports configured"

        return `Port ${port.exposedPort} is outside this node's allowed pool (ENVIRONMENT_AVAILABLE_PORTS: ${ranges}). ` +
            "Ask the node admin to add the port to the pool on the node and restart Velez."
    }

    function addPort() {
        if (!onChange) {
            return
        }

        onChange([...ports, {servicePort: 80, exposedPort: 80}])
    }

    function onIndexDelete(index: number) {
        if (!onChange) {
            return
        }

        setValidity({})
        onChange(ports.filter((_, i) => i !== index))
    }

    function onPortChange(index: number) {
        return (portFrom: number, portTo: number | null) => {
            if (!onChange) return

            onChange(ports.map((p, i) => (i === index ? {servicePort: portFrom, exposedPort: portTo} : p)))
        }
    }

    return (
        <ValuesMapping
            header="Ports:"
            onAdd={addPort}
            onDelete={onIndexDelete}
        >
            {ports.map((p: Port, index: number) => (
                <PortMapping
                    key={index}
                    portFrom={p.servicePort}
                    portTo={p.exposedPort}
                    isRunning={isRunning}
                    onValidityChange={(isValid) => setValidity((previous) => ({
                        ...previous, [index]: {port: p.exposedPort, isValid},
                    }))}
                    onChange={onPortChange(index)}
                    exposedPortError={exposedPortError(p)}
                />
            ))}
        </ValuesMapping>
    )
}
