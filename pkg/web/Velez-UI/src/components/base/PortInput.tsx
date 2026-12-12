import {useEffect, useMemo, useRef, useState} from "react"
import {Input} from "@vervstack/chures"
import {useQuery} from "@tanstack/react-query"

import cls from "@/components/base/PortInput.module.css"
import {checkPortAvailability} from "@/processes/queries/portAvailability.ts"
import {expandAvailablePorts} from "@/processes/availablePorts.ts"
import {useVersionQuery} from "@/processes/queries/version.ts"

interface Props {
    value: number | null
    onChange(value: number | null): void
    label?: string
    placeholder?: string
    disabled?: boolean
    descriptionId?: string
    isCurrentPort?: boolean
    onValidityChange?(isValid: boolean): void
}

export default function PortInput(props: Props) {
    const {value, onChange, label, placeholder, disabled, descriptionId} = props
    const {onValidityChange, isCurrentPort} = props
    const validityCallback = useRef(onValidityChange)
    validityCallback.current = onValidityChange
    const [debouncedPort, setDebouncedPort] = useState(value)
    const version = useVersionQuery()
    const ranges = version.data?.availablePorts
    const pool = useMemo(() => expandAvailablePorts(ranges ?? []), [ranges])
    const isOutsidePool = value !== null && ranges !== undefined && !pool.has(value)
    const query = useQuery({
        queryKey: ["portAvailability", debouncedPort],
        queryFn: () => checkPortAvailability(debouncedPort ?? 0),
        enabled: !disabled && debouncedPort !== null && debouncedPort === value && !isOutsidePool,
        staleTime: 30000,
        retry: false,
    })

    useEffect(() => {
        const timer = setTimeout(() => setDebouncedPort(value), 300)
        return () => clearTimeout(timer)
    }, [value])

    const isCurrentOccupied = isCurrentPort === true && query.data?.reason === "already occupied"
    let error: string | undefined
    if (value !== null && isOutsidePool) {
        error = `Port ${value} is outside this node's allowed pool`
    } else if (value !== null && debouncedPort === value && query.data !== undefined &&
        !query.data.available && !isCurrentOccupied) {
        error = query.data.reason === "already occupied" ? `Port ${value} is already occupied`
            : `Port ${value} is outside this node's allowed pool`
    } else if (value !== null && (query.isError || version.isError)) {
        error = "Unable to check port availability"
    }

    const isValid = disabled || value === null || (!error && ranges !== undefined && debouncedPort === value &&
        (query.data?.available === true || isCurrentOccupied) && !query.isFetching)
    useEffect(() => {
        validityCallback.current?.(isValid)
    }, [isValid, value])

    function handleChange(text: string) {
        if (text.trim() === "") {
            onChange(null)
        } else if (/^\d+$/.test(text)) {
            onChange(Number(text))
        }
    }

    return (
        <div className={cls.PortInputContainer}>
            <Input label={label} placeholder={placeholder} value={value === null ? "" : String(value)}
                setValue={handleChange} disabled={disabled} inputMode="numeric"
                inputClassName={error ? cls.Invalid : undefined} aria-label={label}
                aria-invalid={Boolean(error) || undefined} aria-describedby={descriptionId}/>
            {error && <span className={cls.Error} role="alert">{error}</span>}
        </div>
    )
}
