import {Tooltip} from "react-tooltip"

import PortPairInput from "@/components/complex/PortMappingsEditor/PortPairInput.tsx"
import cls from "@/components/smerd/PortMapping.module.css"

interface PortMappingProps {
    portFrom: number
    portTo: number | null

    onChange: (portFrom: number, portTo: number | null) => void

    isRunning?: boolean
    onValidityChange?: (isValid: boolean) => void
    exposedPortError?: string
}

export default function PortMapping({
    portFrom, portTo, onChange, isRunning, exposedPortError, onValidityChange,
}: PortMappingProps) {
    return (
        <div className={cls.PortMappingContainer}>
            <PortPairInput
                servicePort={portFrom}
                onServicePortChange={(nextServicePort) => onChange(nextServicePort, portTo)}
                hostPort={portTo}
                onHostPortChange={(nextHostPort) => onChange(portFrom, nextHostPort)}
                hostLabel={isRunning ? "Not exposed" : portTo ? undefined : "Port will be exposed once you deploy"}
                hostTooltip={exposedPortError || "Exposed to port"}
                isRunning={isRunning}
                onValidityChange={onValidityChange}
            />
            <Tooltip id="open-port"/>
        </div>
    )
}
