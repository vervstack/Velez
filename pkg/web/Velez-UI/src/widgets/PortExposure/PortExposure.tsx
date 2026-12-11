import {useId} from "react"
import {Checkbox} from "@vervstack/chures"
import cn from "classnames"

import cls from "@/widgets/PortExposure/PortExposure.module.css"
import PortInput from "@/components/base/PortInput.tsx"

interface Props {
    isExposed: boolean
    value: string
    disabled?: boolean
    onExposureChange(isExposed: boolean): void
    onValueChange(value: string): void
    onValidityChange?(isValid: boolean): void
}

export default function PortExposure({
    isExposed, value, disabled, onExposureChange, onValueChange, onValidityChange,
}: Props) {
    const descriptionId = useId()

    function handlePortChange(port: number | null) {
        onValueChange(port === null ? "" : String(port))
    }

    return (
        <div className={cls.PortExposureContainer}>
            <Checkbox label="Expose port" checked={isExposed} disabled={disabled} onChange={onExposureChange}/>
            <div className={cn(cls.CollapseWrapper, isExposed && cls.Open)} aria-hidden={!isExposed}>
                <div className={cls.ContentWrapper}>
                    <PortInput label="Port" placeholder="Automatically assigned"
                            value={value === "" ? null : Number(value)} onChange={handlePortChange}
                            disabled={!isExposed || disabled} onValidityChange={onValidityChange}
                            descriptionId={value.trim() === "" ? descriptionId : undefined}/>
                    {value.trim() === "" && (
                        <p id={descriptionId} className={cls.Description}>Automatically assigned</p>
                    )}
                </div>
            </div>
        </div>
    )
}
