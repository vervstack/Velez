import cn from "classnames"

import ArrowForward from "@/assets/icons/ArrowForward.svg"
import OpenInTab from "@/assets/icons/OpenInTab.svg"
import Input from "@/components/base/Input.tsx"
import PortInput from "@/components/base/PortInput.tsx"
import cls from "@/components/complex/PortMappingsEditor/PortPairInput.module.css"
import {getLinkToPort} from "@/model/services/VervPlugins.tsx"

interface PortPairInputProps {
    servicePort?: number
    onServicePortChange?: (port: number) => void

    hostPort: number | null
    onHostPortChange: (port: number | null) => void

    hostLabel?: string
    hostTooltip?: string
    isCurrentPort?: boolean
    isRunning?: boolean
    onValidityChange?: (isValid: boolean) => void
}

export default function PortPairInput({
    servicePort,
    onServicePortChange,
    hostPort,
    onHostPortChange,
    hostLabel,
    hostTooltip,
    isCurrentPort,
    isRunning,
    onValidityChange,
}: PortPairInputProps) {
    const showServicePort = onServicePortChange !== undefined && servicePort !== undefined

    return (
        <div className={cls.PortPairContainer}>
            <div className={cls.PortsPair}>
                {showServicePort && (
                    <div
                        className={cn(cls.Port, cls.PortHelp)}
                        data-tooltip-id="root-tooltip"
                        data-tooltip-content="Service port"
                        data-tooltip-place="top"
                    >
                        <Input
                            inputValue={servicePort > 0 ? servicePort.toString() : ""}
                            onChange={(v: string) => {
                                if (v === "") {
                                    onServicePortChange(0)
                                    return
                                }
                                const parsed = parseInt(v, 10)
                                if (isNaN(parsed)) return
                                onServicePortChange(parsed)
                            }}
                        />
                        <img
                            className={cls.MapArrow}
                            src={ArrowForward}
                            alt="->"
                        />
                    </div>
                )}
                <div
                    className={cn(cls.Port, hostTooltip && cls.PortHelp)}
                    data-tooltip-id={hostTooltip ? "root-tooltip" : undefined}
                    data-tooltip-content={hostTooltip}
                    data-tooltip-place={hostTooltip ? "bottom" : undefined}
                >
                    <PortInput
                        label={hostLabel}
                        value={hostPort}
                        isCurrentPort={isCurrentPort}
                        onValidityChange={onValidityChange}
                        onChange={onHostPortChange}
                    />
                </div>
            </div>
            {hostPort && isRunning ? (
                <div className={cls.OpenPortButton}>
                    <img
                        src={OpenInTab}
                        alt="^"
                        className={cls.OpenPort}
                        data-tooltip-id="root-tooltip"
                        data-tooltip-content="Open port"
                        data-tooltip-place="top-start"
                        onClick={() => {
                            window.open(getLinkToPort(hostPort), "_blank")
                        }}
                    />
                </div>
            ) : null}
        </div>
    )
}
