import {Tooltip} from "react-tooltip";

import OpenInTab from "@/assets/icons/OpenInTab.svg";
import cls from "@/components/smerd/PortMapping.module.css";
import ArrowForward from "@/assets/icons/ArrowForward.svg";
import {getLinkToPort} from "@/model/services/VervPlugins.tsx";
import Input from "@/components/base/Input.tsx";
import PortInput from "@/components/base/PortInput.tsx";

interface PortMappingProps {
    portFrom: number;
    portTo: number | null;

    onChange: (portFrom: number, portTo: number | null) => void;

    isRunning?: boolean
    onValidityChange?: (isValid: boolean) => void
    exposedPortError?: string
}

export default function PortMapping({
    portFrom, portTo, onChange, isRunning, exposedPortError, onValidityChange,
}: PortMappingProps) {
    return (
        <div className={cls.PortMappingContainer}>
            <div className={cls.PortsPair}>
                <div
                    className={cls.Port}

                    data-tooltip-id={"root-tooltip"}
                    data-tooltip-content="Service port"
                    data-tooltip-place="top"
                >
                    <Input
                        inputValue={portFrom > 0 ? portFrom.toString() : ''}
                        onChange={(v: string) => {
                            if (v == '') {
                                onChange(0, portTo)
                            }
                            const newP = parseInt(v)
                            if (isNaN(newP)) return
                            onChange(parseInt(v), portTo)
                        }}
                    />
                    <img
                        className={cls.MapArrow}
                        src={ArrowForward}
                        alt={'->'}
                    />
                </div>
                <div
                    className={cls.Port}
                    data-tooltip-id={"root-tooltip"}
                    data-tooltip-content={exposedPortError || "Exposed to port"}
                    data-tooltip-place="bottom"
                >
                    <PortInput
                        label={isRunning ? "Not exposed" : portTo ? undefined : "Port will be exposed once you deploy"}
                        value={portTo}
                        onValidityChange={onValidityChange}
                        onChange={(value) => onChange(portFrom, value)}
                    />
                </div>
            </div>
            {portTo && isRunning ?
                <div className={cls.OpenPortButton}>
                    <img
                        src={OpenInTab}
                        alt={'^'}

                        className={cls.OpenPort}

                        data-tooltip-id={"root-tooltip"}
                        data-tooltip-content="Open port"
                        data-tooltip-place="top-start"
                        onClick={() => {
                            window.open(getLinkToPort(portTo), "_blank")
                        }}
                    />
                </div>
                :
                null
            }

            <Tooltip
                id={"open-port"}
            />
        </div>
    )
}
