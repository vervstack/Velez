import {useId} from "react"
import {Checkbox, Input} from "@vervstack/chures"
import cn from "classnames"

import cls from "@/widgets/PortExposure/PortExposure.module.css"
import {parsePortExposure} from "@/widgets/PortExposure/processes/parsePortExposure.ts"

const PORT_ERROR = "Enter a whole port from 1 to 65535"

interface Props {
    isExposed: boolean
    value: string
    disabled?: boolean
    onExposureChange(isExposed: boolean): void
    onValueChange(value: string): void
}

export default function PortExposure({isExposed, value, disabled, onExposureChange, onValueChange}: Props) {
    const descriptionId = useId()
    const port = parsePortExposure(value)

    return (
        <div className={cls.PortExposureContainer}>
            <Checkbox label="Expose port" checked={isExposed} disabled={disabled} onChange={onExposureChange}/>

            <div className={cn(cls.CollapseWrapper, isExposed && cls.Open)} aria-hidden={!isExposed}>
                <div className={cls.ContentWrapper}>
                    <Input
                        className={cls.Field}
                        label="Port"
                        aria-label="Port"
                        aria-invalid={port === null || undefined}
                        aria-describedby={port === undefined ? descriptionId : undefined}
                        inputMode="numeric"
                        value={value}
                        setValue={onValueChange}
                        disabled={!isExposed || disabled}
                        error={port === null ? PORT_ERROR : undefined}
                    />
                    {port === undefined && (
                        <p id={descriptionId} className={cls.Description}>Automatically assigned</p>
                    )}
                </div>
            </div>
        </div>
    )
}
